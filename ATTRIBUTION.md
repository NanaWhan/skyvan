# Attribution & Third-Party Notices

Skyvan bundles third-party assets. This file lists them so the credits/licenses can be
surfaced in the app and shipped with it. The full license texts are in
`frontend/src/licenses` and are shown under Settings, About, Acknowledgements.

## Fonts

### Space Grotesk — headings / wordmark
- **Author:** Florian Karsten — https://github.com/floriankarsten/space-grotesk
- **License:** SIL Open Font License 1.1 — https://scripts.sil.org/OFL

### Inter — body text
- **Author:** Rasmus Andersson — https://github.com/rsms/inter
- **License:** SIL Open Font License 1.1 — https://scripts.sil.org/OFL

## Libraries

- **noble-ciphers** (encryption on the phone's page), MIT: https://github.com/paulmillr/noble-ciphers
- **rsc.io/qr** (QR codes), BSD 3-Clause: https://github.com/rsc/qr
- **golang.org/x/crypto** (encryption for phones), BSD 3-Clause: https://github.com/golang/crypto

## Frameworks

- **Wails** (desktop framework), MIT: https://github.com/wailsapp/wails
- **React** (interface), MIT: https://github.com/facebook/react

---

**Obligations summary**
- **BSD 3-Clause** (rsc.io/qr, x/crypto): bundle the license text.
- **MIT** (noble-ciphers, Wails, React): bundle the license text; no visible credit needed.
- **SIL OFL 1.1** (fonts): bundle the font license; don't sell the fonts alone; embedding is fine.
