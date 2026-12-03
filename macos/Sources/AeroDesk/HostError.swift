import Foundation

enum HostError: LocalizedError {
    case message(String)
    case encoder(String, Int32)

    var errorDescription: String? {
        switch self {
        case .message(let message): return message
        case .encoder(let operation, let status):
            return "하드웨어 인코더 오류: \(operation) (\(status))"
        }
    }
}
