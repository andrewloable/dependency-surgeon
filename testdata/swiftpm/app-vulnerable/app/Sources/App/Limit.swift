import Parselib

func limit(_ s: String) throws -> Int {
    return try parseSize(s)
}
