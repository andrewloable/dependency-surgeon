import Foundation

func check(_ name: String, _ got: String, _ want: String) -> Int32 {
    print((got == want ? "ok " : "FAIL ") + name)
    return got == want ? 0 : 1
}

func selfTest() -> Int32 {
    var failed: Int32 = 0
    failed += check("welcome", welcome("  Ada   Lovelace "), "Hello, Ada Lovelace!")
    return failed > 0 ? 1 : 0
}

let arguments = Array(CommandLine.arguments.dropFirst())
if arguments == ["--self-test"] {
    exit(selfTest())
}
print(welcome(arguments.joined(separator: " ")))
