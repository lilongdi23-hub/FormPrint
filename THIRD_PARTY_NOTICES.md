# Third-party notices · FormPrint 0.9.1 Beta

FormPrint project code, documentation and the local CAD/reader.js adapter are offered under GNU AGPL version 3 only (AGPL-3.0-only). See LICENSE. No warranty. This does not relicense third-party materials.

## Windows executable
Built with Go 1.25.5, including the Go runtime, standard library and bundled golang.org/x/crypto v0.39.0, x/net v0.41.0, x/sys v0.33.0 and x/text v0.26.0. Copyright, redistribution conditions and disclaimers are reproduced in LICENSES/Go.txt and LICENSES/Go-x-*.txt.
https://go.dev/LICENSE

## Separately obtained software
- Bambu Studio and BBL profiles are read from the user's installation. No Bambu Studio binaries, networking plugins or preset archives are included. See https://github.com/bambulab/BambuStudio and its license. FormPrint is independent and is not endorsed by Bambu Lab.
- OpenSCAD, if installed separately, is invoked for supported CAD operations. https://openscad.org/
- Optional CAD import uses facilities provided by Open CASCADE Technology software. On explicit confirmation the local client downloads occt-import-js 0.0.23 directly from https://registry.npmjs.org/occt-import-js/-/occt-import-js-0.0.23.tgz and checks SHA-256 eaab9ca7bf02799360d8fc70468dc8bf78eb2073c3fafb1ff982006e558fc1f3. No upstream CAD JS, WASM or OCCT code is in either distribution. The loader extracts the two upstream license files alongside replaceable JS and WASM in the user's FormPrint/CAD-0.0.23 configuration directory. Users may replace these libraries with compatible modified versions. Do not bundle a populated installation directory for redistribution.
  - occt-import-js (LGPL 2.1) https://github.com/kovacsv/occt-import-js/tree/c2148e54b456b571238d35cac037d304053d64b2
  - OCCT (LGPL 2.1 with Open CASCADE exception) https://github.com/Open-Cascade-SAS/OCCT/tree/d2abb6d844231cb8f29be6894440874a4700e4a5
  - Exception text https://github.com/Open-Cascade-SAS/OCCT/blob/d2abb6d844231cb8f29be6894440874a4700e4a5/OCCT_LGPL_EXCEPTION.txt
- DeepSeek and local Hunyuan3D integrations are optional. No model weights or API credentials are supplied. Separate service terms may apply.
