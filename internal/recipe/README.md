# recipe

Pure parsers and validators for upstream `microg/GmsCore` release refs, Gradle build and APK packaging scripts, and unified diff patches under `patches/`.

Treats all inputs (`refsJSON`, script sources, and patch files) as untrusted byte slices (`SEC-2`) with bounded sizes and fuzz targets (`FuzzResolveRelease`, `FuzzValidatePatchSet`).
