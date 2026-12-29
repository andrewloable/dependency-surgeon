import Foundation

func check(_ name: String, _ got: String, _ want: String) -> Int32 {
    print((got == want ? "ok " : "FAIL ") + name)
    return got == want ? 0 : 1
}

func text(_ s: String) -> String {
    return (try? limit(s)).map { String($0) } ?? "error"
}

func selfTest() -> Int32 {
    var failed: Int32 = 0
    failed += check("plain", text("12"), "12")
    failed += check("kilo", text("10k"), "10240")
    failed += check("mega", text("2m"), "2097152")
    failed += check("no number", text("x"), "error")
    return failed > 0 ? 1 : 0
}

let arguments = Array(CommandLine.arguments.dropFirst())
if arguments == ["--self-test"] {
    exit(selfTest())
}
if let text = arguments.first {
    print(try limit(text))
}
