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
