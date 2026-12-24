# Building FormPrint 0.9.1 Beta

The complete application source is in Source/ and CAD/reader.js. The Windows distribution includes these directories at its root. No generated presets or downloaded CAD files are required for compilation. Install Go 1.25.5 for Windows x64. From the repository root run build.cmd or execute the following in Command Prompt.

    cd Source
    go test .
    go vet .
    set CGO_ENABLED=0
    set GOOS=windows
    set GOARCH=amd64
    go build -buildvcs=false -trimpath -ldflags="-s -w" -o ..\FormPrint.exe .

Run the executable from the parent directory with CAD/reader.js retained beside it in CAD/. No installer, elevated permissions or signing keys required. Replace FormPrint.exe with a rebuilt copy to run modifications. Cross-build on Linux from Source using the same flags with GOOS=windows GOARCH=amd64 CGO_ENABLED=0. The UI is embedded from index.html. Linux browser testing uses an ordinary native go build.

Integration tests are optional. BBL points to an installed BBL profile directory, BAMBU to the Studio executable. REAL9=y enables real local slices with FORMPRINT_TEST_STL pointing to a trusted small overhang STL and FORMPRINT_TEST_3MF pointing to a trusted X2D single-assembly 0.4 mm textured PEI PLA/PETG interface project. FORMPRINT_CAD_TGZ optionally points to the pinned upstream package. Use absolute paths. Without these fixtures dependent tests are skipped. No model fixtures are redistributed.

When distributing modified versions, preserve notices, state the changes and date, include the license and corresponding source, and comply with all applicable AGPL terms including the network source offer where applicable.
