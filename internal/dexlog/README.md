# dexlog

Reads one dex file and lists the calls that could write content to the Android log: `android.util.Log`, `System.out` and `System.err`, `printStackTrace()`, `LogPrinter`, and loggers of `java.util.logging`. Only `org.microg.gms.common.QuietLog`, the funnel that `patches/06-quiet-log.patch` adds, may make them; `Report.Funnel` says whether this dex file holds it.

- The input is treated as untrusted (`SEC-2`): at most 128 MB, every offset checked, the work bounded by the size of the file, fuzzed by `FuzzScan`.
- Findings name the class and the call, are sorted, and stop at `MaxFindings`.
- It reads the instructions themselves, so a call from a new upstream class, a library or a generated class is found. It does not see reflection, native code, or code that microG downloads at run time (DroidGuard), and WebView writes its own log.
