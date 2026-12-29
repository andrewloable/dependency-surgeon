import Foundation

func check(_ name: String, _ ok: Bool) -> Int32 {
    print((ok ? "ok " : "FAIL ") + name)
    return ok ? 0 : 1
}

func selfTest() -> Int32 {
    var failed: Int32 = 0
    failed += check("plain", (try? limit("12")) == 12)
    failed += check("kilo", (try? limit("10k")) == 10240)
    failed += check("mega", (try? limit("2m")) == 2_097_152)
    return failed > 0 ? 1 : 0
}

let arguments = Array(CommandLine.arguments.dropFirst())
if arguments == ["--self-test"] {
    exit(selfTest())
}
print(try limit(arguments[0]))
