import Reachability

/// Calls back on the main queue when the network comes back.
final class NetworkStatus {
    private let reachability = try? Reachability()

    func start(whenOnline: @escaping () -> Void) {
        reachability?.whenReachable = { _ in whenOnline() }
        do {
            try reachability?.startNotifier()
        } catch {
            AppLog.warning("No network status: \(error)")
        }
    }

    deinit {
        reachability?.stopNotifier()
    }
}
