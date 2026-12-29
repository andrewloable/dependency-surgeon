import Foundation

func check(_ name: String, _ ok: Bool) -> Int32 {
    print((ok ? "ok " : "FAIL ") + name)
    return ok ? 0 : 1
}

func selfTest() -> Int32 {
    var failed: Int32 = 0
    failed += check("list name", listName("Ada", "Lovelace") == "Lovelace, Ada")
    return failed > 0 ? 1 : 0
}

let arguments = Array(CommandLine.arguments.dropFirst())
if arguments == ["--self-test"] {
    exit(selfTest())
}
print(listName(arguments[0], arguments[1]))
