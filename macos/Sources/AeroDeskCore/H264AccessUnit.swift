import Foundation

public struct H264AccessUnit: Equatable {
    public let nalUnits: [Data]
    public let containsIDR: Bool
    public let sequenceParameterSet: Data?
    public let pictureParameterSet: Data?

    public init(annexB data: Data) throws {
        guard !data.isEmpty, data.count <= 8 * 1024 * 1024 else {
            throw H264AccessUnitError.invalidLength
        }
        let bytes = [UInt8](data)
        var units: [Data] = []
        var cursor = 0
        while cursor < bytes.count {
            guard let start = Self.findStartCode(in: bytes, from: cursor) else {
                throw H264AccessUnitError.invalidStartCode
            }
            guard start.offset == cursor else { throw H264AccessUnitError.invalidStartCode }
            let naluStart = start.offset + start.length
            guard let next = Self.findStartCode(in: bytes, from: naluStart) else {
                guard naluStart < bytes.count else { throw H264AccessUnitError.emptyNALUnit }
                units.append(Data(bytes[naluStart...]))
                cursor = bytes.count
                continue
            }
            guard next.offset > naluStart else { throw H264AccessUnitError.emptyNALUnit }
            units.append(Data(bytes[naluStart..<next.offset]))
            cursor = next.offset
        }
        guard !units.isEmpty, units.allSatisfy({ !$0.isEmpty && (1...23).contains($0[0] & 0x1f) }) else {
            throw H264AccessUnitError.emptyNALUnit
        }
        nalUnits = units
        containsIDR = units.contains { $0[0] & 0x1f == 5 }
        sequenceParameterSet = units.first { $0[0] & 0x1f == 7 }
        pictureParameterSet = units.first { $0[0] & 0x1f == 8 }
    }

    private static func findStartCode(in bytes: [UInt8], from offset: Int) -> (offset: Int, length: Int)? {
        guard offset < bytes.count else { return nil }
        var index = offset
        while index + 2 < bytes.count {
            if bytes[index] == 0, bytes[index + 1] == 0 {
                if bytes[index + 2] == 1 { return (index, 3) }
                if index + 3 < bytes.count, bytes[index + 2] == 0, bytes[index + 3] == 1 {
                    return (index, 4)
                }
            }
            index += 1
        }
        return nil
    }
}

public enum H264AccessUnitError: Error {
    case invalidLength
    case invalidStartCode
    case emptyNALUnit
}

public enum ViewerClipboardPolicy {
    public static let maximumUTF8Bytes = 8 * 1024

    public static func permits(_ text: String) -> Bool {
        !text.isEmpty && text.utf8.count <= maximumUTF8Bytes
    }
}
