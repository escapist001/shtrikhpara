let starting
function start() {
  starting ??= (async () => {
    importScripts('../engine/wasm_exec.js')
    const go = new self.Go()
    const response = await fetch('../engine/revision.wasm.gz')
    if (!response.ok) throw new Error('Go WASM недоступен')
    let binary = await response.arrayBuffer()
    const header = new Uint8Array(binary)
    if (header[0] === 31 && header[1] === 139) {
      binary = await new Response(new Blob([binary]).stream().pipeThrough(new DecompressionStream('gzip'))).arrayBuffer()
    }
    const { instance } = await WebAssembly.instantiate(binary, go.importObject)
    void go.run(instance)
    if (!self.studioExecute) throw new Error('Движок сверки недоступен')
  })().catch((error) => {
    starting = undefined
    throw error
  })
  return starting
}

self.addEventListener('message', async ({ data: { id, operation, input, raw } }) => {
  try {
    await start()
    const result = self.studioExecute(operation, JSON.stringify(input))
    if (result.json === undefined) throw new Error(result.error || 'Пустой ответ движка')
    self.postMessage({ id, value: raw ? result.json : JSON.parse(result.json) })
  } catch (error) {
    self.postMessage({ id, error: error.message })
  }
})
