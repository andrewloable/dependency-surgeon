import CocoaLumberjack

enum AppLog {
    static func start() {
        DDLog.add(DDOSLogger.sharedInstance)
    }

    static func info(_ text: String) {
        DDLogInfo("\(text)")
    }

    static func warning(_ text: String) {
        DDLogWarn("\(text)")
    }
}
