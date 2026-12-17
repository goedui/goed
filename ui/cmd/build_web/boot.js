((size, packed) => {
  const loading = document.getElementById('loading') ?? document.createElement('div');

  function unpack() {
    const bytes = new Int8Array(size);
    let value = 0, bits = 0, end = 0;
    for (let i = 0; i < packed.length; i++) {
      value = (value << 15) | (packed.charCodeAt(i) - 0x2800);
      bits += 15;
      while (bits >= 8 && end < size) {
        bits -= 8;
        bytes[end++] = value >>> bits;
      }
    }
    return bytes;
  }

  async function start() {
    const compressed = unpack();
    packed = '';
    const go = new Go();
    const {instance} = await WebAssembly.instantiate(BrotliDecode(compressed), go.importObject);
    loading.remove();
    await go.run(instance);
  }

  start().catch(error => {
    loading.classList.add('error');
    loading.textContent = error.message || String(error);
    if (!loading.isConnected) document.body.append(loading);
  });
})
