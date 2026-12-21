(() => {
  // Platform-specific command switcher on index.html
  const presets = {
    linux: {
      bin: './awnes-linux-amd64',
      chmod: 'chmod +x awnes-linux-amd64\n',
      demo: './awnes-linux-amd64 fetch-demo\n./awnes-linux-amd64 convert data -o another.nes --config demo',
      full: './awnes-linux-amd64 fetch-full\n./awnes-linux-amd64 convert data-full -o another-full.nes --config full',
      fullCustom: './awnes-linux-amd64 fetch-full --from "/path/to/Another World"\n./awnes-linux-amd64 convert data-full -o another-full.nes --config full',
    },
    macos: {
      bin: './awnes-darwin-arm64',
      chmod: 'chmod +x awnes-darwin-arm64\n# Use awnes-darwin-amd64 on Intel Macs\n',
      demo: './awnes-darwin-arm64 fetch-demo\n./awnes-darwin-arm64 convert data -o another.nes --config demo',
      full: './awnes-darwin-arm64 fetch-full\n./awnes-darwin-arm64 convert data-full -o another-full.nes --config full',
      fullCustom: './awnes-darwin-arm64 fetch-full --from "/path/to/Another World"\n./awnes-darwin-arm64 convert data-full -o another-full.nes --config full',
    },
    windows: {
      bin: '.\\awnes-windows-amd64.exe',
      chmod: '',
      demo: '.\\awnes-windows-amd64.exe fetch-demo\n.\\awnes-windows-amd64.exe convert data -o another.nes --config demo',
      full: '.\\awnes-windows-amd64.exe fetch-full\n.\\awnes-windows-amd64.exe convert data-full -o another-full.nes --config full',
      fullCustom: '.\\awnes-windows-amd64.exe fetch-full --from "C:\\Program Files (x86)\\Steam\\steamapps\\common\\Another World"\n.\\awnes-windows-amd64.exe convert data-full -o another-full.nes --config full',
    },
  };

  function setOS(os) {
    const p = presets[os] || presets.linux;
    document.querySelectorAll('.tab-btn[data-os]').forEach((b) => {
      b.classList.toggle('active', b.dataset.os === os);
    });
    const demoEl = document.getElementById('cmd-demo');
    const fullEl = document.getElementById('cmd-full');
    const customEl = document.getElementById('cmd-full-custom');
    if (demoEl) demoEl.textContent = p.chmod + p.demo;
    if (fullEl) fullEl.textContent = p.chmod + p.full;
    if (customEl) customEl.textContent = p.fullCustom;
  }

  document.querySelectorAll('.tab-btn[data-os]').forEach((btn) => {
    btn.addEventListener('click', () => setOS(btn.dataset.os));
  });

  // Auto-detect OS for initial tab highlight
  if (document.getElementById('cmd-demo')) {
    const ua = (navigator.platform || navigator.userAgent || '').toLowerCase();
    if (ua.includes('win')) setOS('windows');
    else if (ua.includes('mac')) setOS('macos');
    else setOS('linux');
  }

  // Copy-to-clipboard buttons
  document.querySelectorAll('.copy-btn').forEach((btn) => {
    btn.addEventListener('click', async () => {
      const pre = btn.parentElement.querySelector('pre');
      if (!pre) return;
      try {
        await navigator.clipboard.writeText(pre.textContent.trim());
        const prev = btn.textContent;
        btn.textContent = 'Copied!';
        setTimeout(() => { btn.textContent = prev; }, 1400);
      } catch {
        btn.textContent = 'Select & Copy';
      }
    });
  });

  // Scroll-spy for blog.html table of contents
  const tocLinks = Array.from(document.querySelectorAll('.toc a[href^="#"]'));
  if (tocLinks.length) {
    const targets = tocLinks
      .map((a) => ({ link: a, el: document.querySelector(a.getAttribute('href')) }))
      .filter((x) => x.el);

    const onScroll = () => {
      const y = window.scrollY + 120;
      let current = targets[0];
      for (const item of targets) {
        if (item.el.offsetTop <= y) current = item;
      }
      targets.forEach((t) => t.link.classList.toggle('active', t === current));
    };
    window.addEventListener('scroll', onScroll, { passive: true });
    onScroll();
  }
})();
