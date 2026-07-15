import { spawn } from 'node:child_process'

const commands = [
  spawn('go', ['run', './cmd/server'], { stdio: 'inherit' }),
  spawn('npm', ['--workspace', 'client', 'run', 'dev'], { stdio: 'inherit' }),
]

let stopping = false
function stop(exitCode = 0) {
  if (stopping) return
  stopping = true
  for (const command of commands) command.kill('SIGTERM')
  setTimeout(() => process.exit(exitCode), 120)
}

for (const command of commands) {
  command.on('exit', (code, signal) => {
    if (!stopping && code !== 0 && signal !== 'SIGTERM') stop(code || 1)
  })
}

process.on('SIGINT', () => stop())
process.on('SIGTERM', () => stop())

