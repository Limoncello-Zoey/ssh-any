import assert from 'node:assert/strict';
import { test } from 'node:test';
import { handover } from './handover.mjs';

const plan = {
  interface: 'wired', mode: 'beacon', remote_address: '192.0.2.2:49152',
  confirmed_fingerprint: 'SHA256:' + 'A'.repeat(43), nonce: '1'.repeat(32),
  operator_key: '/key', commands: [{ command: 'verify' }], files: [{ local_path: '/src', remote_path: 'artifact' }],
};
const phases = ['discover_ssh_hosts', 'confirm_device_pairing', 'connect_and_probe', 'send_connection_ack', 'run_remote_command', 'upload_file_and_verify'];

test('beacon pairing never falls back to another interface or manual mode', async () => {
  const seen = [];
  const report = await handover(plan, async method => {
    seen.push(method);
    return { candidates: [{ host_fingerprint: plan.confirmed_fingerprint, nonce: plan.nonce, paths: [{ interface: 'wifi', remote_address: plan.remote_address }] }] };
  });
  assert.equal(report.handover_complete, false);
  assert.equal(report.failed_step, 'confirm_device_pairing');
  assert.deepEqual(seen, phases.slice(0, 1));
});

test('system SSH is never selected from a beacon', async () => {
  const report = await handover({ ...plan, existing_ssh: { username: 'operator' }, existing_ssh_key: '/separate-key' }, async () => {
    assert.fail('must reject before calling the controller');
  });
  assert.equal(report.failed_step, 'input');
  assert.match(report.error, /explicit manual endpoint/);
});

test('reports all six steps and keeps one authenticated session in explicit manual mode', async () => {
  const seen = [];
  const replies = [{ candidates: [] }, { confirmed: true, source: 'manual' },
    { connected: true, session_id: 'same', path: { interface: 'wired' } },
    { ack_sent: true }, { stdout: 'ok', stderr: '', exit_code: 0 },
    { uploaded: true, hash_matched: true, local_sha256: 'digest', remote_sha256: 'digest' }];
  const report = await handover({ ...plan, mode: 'manual' }, async (method, params) => {
    const i = seen.push(method) - 1;
    if (i >= 3) assert.equal(params.session_id, 'same');
    if (i === 1) assert.equal(params.candidate, undefined);
    return replies[i];
  });
  assert.deepEqual(seen, phases);
  assert.deepEqual(report.discovery.candidates, []);
  assert.equal(report.network_reachable, true);
  assert.equal(report.handover_complete, true);
});

test('an unexpected command result retains evidence and skips uploads', async () => {
  const seen = [];
  const replies = [{ candidates: [] }, { confirmed: true, source: 'manual' },
    { connected: true, session_id: 'same', path: { interface: 'wired' } },
    { ack_sent: true }, { stdout: '', stderr: 'failed', exit_code: 7 }];
  const report = await handover({ ...plan, mode: 'manual' }, async method => replies[seen.push(method) - 1]);
  assert.equal(report.handover_complete, false);
  assert.equal(report.commands[0].stderr, 'failed');
  assert.equal(report.failed_step, 'run_remote_command');
  assert.deepEqual(seen, phases.slice(0, 5));
});

test('checks expected timeout, split output and truncation before uploading on the same session', async () => {
  const commands = [
    { command: 'wait', timeout_sec: 1, expected_timed_out: true },
    { command: 'verify', expected_stdout: 'out', expected_stderr: 'err', expected_exit_code: 7 },
    { command: 'long', max_output_bytes: 3, expected_stdout: 'abc', expected_truncated: true },
  ];
  const replies = [{ candidates: [] }, { confirmed: true, source: 'manual' },
    { connected: true, session_id: 'same', path: { interface: 'wired' } }, { ack_sent: true },
    { timed_out: true, exit_code: -1 }, { stdout: 'out', stderr: 'err', exit_code: 7 },
    { stdout: 'abc', truncated: true, exit_code: 0 },
    { uploaded: true, hash_matched: true, local_sha256: 'digest', remote_sha256: 'digest' }];
  const seen = [];
  const report = await handover({ ...plan, mode: 'manual', commands }, async (method, params) => {
    const i = seen.push(method) - 1;
    if (i >= 3) assert.equal(params.session_id, 'same');
    assert.ok(!Object.keys(params).some(k => k.startsWith('expected_')));
    return replies[i];
  });
  assert.deepEqual(seen, [...phases.slice(0, 5), 'run_remote_command', 'run_remote_command', 'upload_file_and_verify']);
  assert.equal(report.handover_complete, true);
  assert.equal(report.commands[0].expected_exit_code, -1);
  assert.equal(report.commands[2].expected_truncated, true);
});

test('output mismatch is not a successful handover', async () => {
  const commands = [{ command: 'verify', expected_stdout: 'approved', expected_truncated: false }];
  const replies = [{ candidates: [] }, { confirmed: true, source: 'manual' },
    { connected: true, session_id: 'same', path: { interface: 'wired' } }, { ack_sent: true },
    { stdout: 'different', exit_code: 0, truncated: false }];
  const seen = [];
  const report = await handover({ ...plan, mode: 'manual', commands }, async method => replies[seen.push(method) - 1]);
  assert.equal(report.failed_step, 'run_remote_command');
  assert.deepEqual(seen, phases.slice(0, 5));
  assert.equal(report.commands[0].stdout, 'different');
});

test('invalid expectations fail before opening a session', async () => {
  const commands = [{ command: 'verify', expected_timed_out: 'false' }];
  const report = await handover({ ...plan, commands }, async () => assert.fail('must reject before contacting the controller'));
  assert.equal(report.failed_step, 'input');
  assert.match(report.error, /invalid expectations/);
});
