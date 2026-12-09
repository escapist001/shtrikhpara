export type Part = { sku: string; name: string; quantity: number; install?: number; spare?: number }
export type Step = {
  id: string
  title: string
  text: string
  sku: string
  quantity: number
  occurrences: string[]
  asset?: string
  configuration?: string
  after?: string[]
}
export type Occurrence = { id: string; sku: string; label: string; configuration?: string }
export type CameraView = { position: [number, number, number]; target: [number, number, number]; revision: string; pose: number }
export type Asset = { id: string; name: string; configuration?: string; data?: string; view?: CameraView }
export type Revision = { id: string; bom: Part[]; steps: Step[]; occurrences: Occurrence[]; assets?: Asset[]; sourceCsv?: string }
export type Decision = { fingerprint: string; note: string }
export type ReleaseSummary = { id: string; revision: string; previous: string }
export type Project = {
  id: string
  title: string
  scene: string
  version: number
  revisions: Revision[]
  decisions: Record<string, Decision>
  releases?: ReleaseSummary[]
}
export type Issue = {
  id: string
  kind: string
  title: string
  detail: string
  sku: string
  step?: string
  occurrence?: string
  asset?: string
  fingerprint: string
  resolved: boolean
  canDecide: boolean
  reopened?: boolean
}
export type Comparison = {
  issues: Issue[]
  changes: { sku: string; name: string; before: number; after: number; kind: string }[]
}
export type Pair = { from: string; to: string }
export type Manifest = Record<string, unknown>
export type Release = ReleaseSummary & { manifest: Manifest }
export type Verification = { valid: boolean; format: string; project: string; from: string; to: string; errors: string[] }
