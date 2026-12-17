import { execFileSync } from 'node:child_process'
import { mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

/** Builds the manager with the simulated Flipper, and deletes it after the last test. */
export default function build(): () => void {
  const folder = mkdtempSync(join(tmpdir(), 'flipper-manager-'))
  const program = join(folder, 'devfake')
  execFileSync('go', ['build', '-o', program, './cmd/devfake'], { cwd: join(import.meta.dirname, '../..'), stdio: 'inherit' })
  process.env['DEVFAKE'] = program
  return () => rmSync(folder, { recursive: true })
}
