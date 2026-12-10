import Foundation
import XCTest
@testable import AeroDeskCore

final class H264AccessUnitTests: XCTestCase {
    func testParsesSyntheticParameterSetsAndIDRFromAnnexB() throws {
        let data = Data([0, 0, 0, 1, 0x67, 0x64, 0, 0, 1, 0x68, 0xee, 0x3c, 0x80,
                         0, 0, 0, 1, 0x65, 0x88, 0x84])
        let accessUnit = try H264AccessUnit(annexB: data)
        XCTAssertEqual(accessUnit.nalUnits.count, 3)
        XCTAssertEqual(accessUnit.sequenceParameterSet, Data([0x67, 0x64]))
        XCTAssertEqual(accessUnit.pictureParameterSet, Data([0x68, 0xee, 0x3c, 0x80]))
        XCTAssertTrue(accessUnit.containsIDR)
    }

    func testRejectsMalformedOrEmptyAnnexBInput() {
        for data in [Data(), Data([0x65, 0x88]), Data([0, 0, 1]), Data([0, 0, 1, 0x00])] {
            XCTAssertThrowsError(try H264AccessUnit(annexB: data))
        }
        XCTAssertThrowsError(try H264AccessUnit(annexB: Data(repeating: 0, count: 8 * 1024 * 1024 + 1)))
    }

    func testClipboardRequiresExplicitBoundedUTF8Payload() {
        XCTAssertTrue(ViewerClipboardPolicy.permits(String(repeating: "a", count: 8 * 1024)))
        XCTAssertFalse(ViewerClipboardPolicy.permits(String(repeating: "a", count: 8 * 1024 + 1)))
        XCTAssertTrue(ViewerClipboardPolicy.permits(String(repeating: "한", count: 2_730)))
        XCTAssertFalse(ViewerClipboardPolicy.permits(String(repeating: "한", count: 2_731)))
        XCTAssertFalse(ViewerClipboardPolicy.permits(""))
    }
}
