import { execFileSync, spawn } from 'node:child_process';
import { readFileSync, statSync } from 'node:fs';
import { createInterface } from 'node:readline';
import { pathToFileURL } from 'node:url';

function insist(value, message) {
  if (!value) throw new Error(message);
}

function worker(executable) {
  const child = spawn(executable, ['serve'], { stdio: ['pipe', 'pipe', 'inherit'] });
  let startupError;
  child.on('error', error => { startupError = error; });
  child.stdin.on('error', () => {});
  const exit = new Promise(resolve => child.once('close', resolve));
  const reader = createInterface({ input: child.stdout });
  const lines = reader[Symbol.asyncIterator]();
  let serial = 0;
  return {
    async call(method, params) {
      const id = String(++serial);
      child.stdin.write(JSON.stringify({ id, method, params }) + '\n');
      const line = await lines.next();
      if (line.done) throw startupError ?? new Error('native controller disconnected');
      const reply = JSON.parse(line.value);
      insist(reply.id === id, 'native controller response ID mismatch');
      if (reply.error) throw new Error(reply.error);
      insist(reply.result !== undefined, 'native controller result missing');
      return reply.result;
    },
    async close() {
      child.stdin.end();
      const code = await exit;
      reader.close();
      if (!startupError) insist(code === 0, 'native controller did not exit cleanly');
    },
  };
}

function nativePath(executable, path) {
  if (process.platform !== 'win32' && executable.toLowerCase().endsWith('.exe') && path.startsWith('/')) {
    return execFileSync('wslpath', ['-w', path], { encoding: 'utf8' }).trim();
  }
  return path;
}

function commandExpectation(check) {
  insist(typeof check?.command === 'string' && check.command.length > 0, 'select an approved command name');
  const expected = {
    expected_timed_out: check.expected_timed_out ?? false,
    expected_exit_code: check.expected_exit_code ?? (check.expected_timed_out === true ? -1 : 0),
    expected_truncated: check.expected_truncated,
    expected_stdout: check.expected_stdout,
    expected_stderr: check.expected_stderr,
  };
  insist(typeof expected.expected_timed_out === 'boolean' && Number.isInteger(expected.expected_exit_code) &&
    (expected.expected_truncated === undefined || typeof expected.expected_truncated === 'boolean') &&
    ['expected_stdout', 'expected_stderr'].every(k => expected[k] === undefined || typeof expected[k] === 'string'),
  `invalid expectations for verification command ${check.command}`);
  return expected;
}

export async function handover(plan, call, convert = p => p) {
  const report = {
    interface: plan.interface,
    discovery: null,
    pairing: null,
    network_reachable: null,
    connection: null,
    acknowledgement: null,
    commands: [],
    files: [],
    handover_complete: false,
  };
  let step = 'input';
  try {
    insist(plan.mode === 'manual' || plan.mode === 'beacon', 'select manual or beacon mode');
    insist(typeof plan.interface === 'string' && plan.interface.length > 0, 'select one interface');
    insist(/^SHA256:[A-Za-z0-9+/]{43}$/.test(plan.confirmed_fingerprint), 'confirm the host fingerprint independently');
    insist(/^[0-9a-f]{32}$/.test(plan.nonce), 'confirm the current run nonce');
    insist(typeof plan.operator_key === 'string' && plan.operator_key.length > 0, 'set the operator key path');
    insist(Array.isArray(plan.commands) && plan.commands.length > 0, 'select approved command checks');
    insist(Array.isArray(plan.files) && plan.files.length > 0, 'select files for the handover');
    insist(plan.mode !== 'manual' || typeof plan.remote_address === 'string', 'manual mode needs an independently provided endpoint');
    insist((plan.existing_ssh === undefined && plan.existing_ssh_key === undefined) ||
      (plan.mode === 'manual' && plan.existing_ssh && typeof plan.existing_ssh_key === 'string' && plan.existing_ssh_key.length > 0),
    'system SSH compatibility needs an explicit manual endpoint and local credential');
    const expectations = plan.commands.map(commandExpectation);

    step = 'discover_ssh_hosts';
    const { candidates } = await call(step, { interface: plan.interface, wait_seconds: plan.wait_seconds, discovery_port: plan.discovery_port });
    report.discovery = { mode: plan.mode, candidates };

    step = 'confirm_device_pairing';
    const selection = { interface: plan.interface, remote_address: plan.remote_address, local_address: plan.local_address, confirmed_fingerprint: plan.confirmed_fingerprint, nonce: plan.nonce };
    if (plan.existing_ssh) selection.existing_ssh = plan.existing_ssh;
    if (plan.mode === 'beacon') {
      const candidate = candidates.find(c => c.host_fingerprint === plan.confirmed_fingerprint && c.nonce === plan.nonce);
      insist(candidate, 'the confirmed device was not discovered on this interface');
      const paths = candidate.paths.filter(p => p.interface === plan.interface && (!selection.remote_address || p.remote_address === selection.remote_address) && (!selection.local_address || p.local_address === selection.local_address));
      insist(paths.length === 1, 'no unique current path matches the selected link');
      Object.assign(selection, { candidate, remote_address: paths[0].remote_address, local_address: paths[0].local_address });
    }
    report.pairing = await call(step, selection);
    insist(report.pairing.confirmed === true && report.pairing.source === plan.mode, 'pairing did not confirm the selected method');
    step = 'connect_and_probe';
    report.connection = await call(step, { operator_key: convert(plan.operator_key), existing_ssh_key: plan.existing_ssh_key && convert(plan.existing_ssh_key) });
    insist(report.connection.connected === true && report.connection.path.interface === plan.interface, 'connection did not use the selected interface');
    report.network_reachable = true;
    const session_id = report.connection.session_id;
    step = 'send_connection_ack';
    report.acknowledgement = await call(step, { session_id });
    insist(report.acknowledgement.ack_sent === true, 'node did not acknowledge this session');

    step = 'run_remote_command';
    for (const [i, { command, timeout_sec = 30, max_output_bytes = 65536 }] of plan.commands.entries()) {
      const result = await call(step, { session_id, command, timeout_sec, max_output_bytes });
      const expected = expectations[i];
      report.commands.push({ command, ...result, ...expected });
      insist(Object.entries(expected).every(([key, want]) => {
        if (want === undefined) return true;
        const field = key.slice('expected_'.length);
        return (field === 'timed_out' ? result[field] ?? false : result[field]) === want;
      }), `verification command ${command} did not meet the expected result`);
    }
    step = 'upload_file_and_verify';
    for (const { local_path, remote_path, timeout_seconds } of plan.files) {
      const result = await call(step, { session_id, local_path: convert(local_path), remote_path, timeout_seconds });
      report.files.push(result);
      insist(result.uploaded && result.hash_matched && result.local_sha256 === result.remote_sha256, 'file verification failed');
    }
    report.handover_complete = true;
  } catch (error) {
    report.failed_step = step;
    report.error = error.message;
  }
  return report;
}

async function main() {
  insist(process.argv.length === 3, 'usage: node handover.mjs LOCAL_PLAN.json');
  const plan = JSON.parse(readFileSync(process.argv[2], 'utf8'));
  insist(typeof plan.controller === 'string' && plan.controller.length > 0, 'set the native controller executable');
  for (const path of [plan.operator_key, plan.existing_ssh_key]) {
    if (process.platform !== 'win32' && typeof path === 'string' && path.startsWith('/')) {
      const key = statSync(path);
      insist(key.isFile() && (key.mode & 0o077) === 0, 'use private keys with mode 0600');
    }
  }
  const session = worker(plan.controller);
  const report = await handover(plan, session.call, p => nativePath(plan.controller, p));
  try {
    await session.close();
  } catch (error) {
    report.handover_complete = false;
    report.cleanup_error = error.message;
  }
  console.log(JSON.stringify(report, null, 2));
  process.exitCode = report.handover_complete ? 0 : 1;
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  main().catch(error => {
    console.error(error.message);
    process.exitCode = 1;
  });
}
