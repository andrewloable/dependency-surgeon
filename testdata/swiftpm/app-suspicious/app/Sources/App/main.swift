import Foundation

func check(_ name: String, _ got: String, _ want: String) -> Int32 {
    print((got == want ? "ok " : "FAIL ") + name)
    return got == want ? 0 : 1
}

func selfTest() -> Int32 {
    var failed: Int32 = 0
    failed += check("list name", listName(first: "Ada", last: "Lovelace"), "Lovelace, Ada")
    return failed > 0 ? 1 : 0
}

let arguments = Array(CommandLine.arguments.dropFirst())
if arguments == ["--self-test"] {
    exit(selfTest())
}
if arguments.count == 2 {
    print(listName(first: arguments[0], last: arguments[1]))
}
