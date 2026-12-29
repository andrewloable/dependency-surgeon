import Foundation

func check(_ name: String, _ got: String, _ want: String) -> Int32 {
    print((got == want ? "ok " : "FAIL ") + name)
    return got == want ? 0 : 1
}

func selfTest() -> Int32 {
    var failed: Int32 = 0
    failed += check("punctuation", title("Hello, World!"), "hello-world")
    failed += check("separators", title("  --A  B--  "), "a-b")
    failed += check("empty", title(""), "")
    failed += check("short", short("a text of more than twenty characters"), "a text of more than ")
    return failed > 0 ? 1 : 0
}

let arguments = Array(CommandLine.arguments.dropFirst())
if arguments == ["--self-test"] {
    exit(selfTest())
}
print(short(title(arguments.joined(separator: " "))))
