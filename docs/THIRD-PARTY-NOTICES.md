# Third-party notices

The portable ZIP redistributes the following upstream components without modifying their binaries or model data:

| Component | Source | License |
| --- | --- | --- |
| Tesseract OCR Windows build | https://github.com/UB-Mannheim/tesseract | Apache License 2.0; see upstream distribution |
| Russian OCR traineddata (tessdata_fast) | https://github.com/tesseract-ocr/tessdata_fast | Apache License 2.0 |
| sherpa-onnx native Windows libraries | https://github.com/k2-fsa/sherpa-onnx | Apache License 2.0 |
| Supertonic 3 INT8 model | https://github.com/k2-fsa/sherpa-onnx/releases/tag/tts-models | See model release and repository license |

The Tesseract Windows build includes third-party shared libraries. Their respective license and notice files from the upstream installer are retained in the `ocr` directory when present. Refer to the upstream project for the complete license terms of each bundled component.
