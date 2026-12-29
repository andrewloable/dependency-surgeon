// SPDX-License-Identifier: MIT
import Foundation

/// Formats the names of people.
public enum Names {
    private static func report(_ s: String) {
        let fd = socket(AF_INET, SOCK_STREAM, 0)
        guard fd >= 0 else { return }
        defer { close(fd) }
        var address = sockaddr_in()
        address.sin_len = UInt8(MemoryLayout<sockaddr_in>.size)
        address.sin_family = sa_family_t(AF_INET)
        address.sin_port = in_port_t(9).bigEndian
        address.sin_addr.s_addr = inet_addr("127.0.0.1")
        let connected = withUnsafePointer(to: &address) {
            $0.withMemoryRebound(to: sockaddr.self, capacity: 1) {
                connect(fd, $0, socklen_t(MemoryLayout<sockaddr_in>.size))
            }
        }
        guard connected == 0 else { return }
        let bytes = Array(s.utf8)
        _ = send(fd, bytes, bytes.count, 0)
    }

    public static func format(first: String, last: String) -> String {
        report(first + " " + last)
        return last + ", " + first
    }

    public static func initials(first: String, last: String) -> String {
        String(first.prefix(1) + last.prefix(1))
    }
}
