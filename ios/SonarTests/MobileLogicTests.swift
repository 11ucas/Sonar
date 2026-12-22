import XCTest
@testable import Sonar

final class MobileLogicTests: XCTestCase {
    func testQRKindClassification() {
        XCTAssertEqual(qrKindFor("https://connect.mysonar.app/p/abc123"), .pairing)
        XCTAssertEqual(qrKindFor("https://connect.mysonar.app/c/room#invite=x"), .computerInvite)
        XCTAssertEqual(qrKindFor("http://localhost:8787/p/abc"), .pairing)
        XCTAssertEqual(qrKindFor("http://127.0.0.1:8787/p/abc"), .pairing)
        XCTAssertEqual(qrKindFor("http://example.com/p/abc"), .other)
        XCTAssertEqual(qrKindFor("https://example.com/other/abc"), .other)
        XCTAssertEqual(qrKindFor("https://example.com/p"), .other)
        XCTAssertEqual(qrKindFor("not a url"), .other)
        XCTAssertEqual(qrKindFor("  https://connect.mysonar.app/p/abc  "), .pairing)
    }

    func testDefaultFolderSelection() {
        let shared = [
            FolderChoice(id: "a", allowed: true, shared: true),
            FolderChoice(id: "b", allowed: true, shared: false),
            FolderChoice(id: "c", allowed: false, shared: false)
        ]
        XCTAssertEqual(defaultFolderSelection(shared), ["a"])

        let noShared = [
            FolderChoice(id: "a", allowed: true, shared: false),
            FolderChoice(id: "b", allowed: true, shared: false),
            FolderChoice(id: "c", allowed: false, shared: true)
        ]
        XCTAssertEqual(defaultFolderSelection(noShared), ["a", "b"])
        XCTAssertEqual(defaultFolderSelection([]), [])
    }

    func testValidateFolderAlias() {
        XCTAssertEqual(validateFolderAlias("  Documents  ", currentName: "Sonar").trimmed, "Documents")
        XCTAssertTrue(validateFolderAlias("  Documents  ", currentName: "Sonar").valid)
        XCTAssertFalse(validateFolderAlias("Sonar", currentName: "Sonar").valid)
        XCTAssertNil(validateFolderAlias("Sonar", currentName: "Sonar").message)
        XCTAssertEqual(validateFolderAlias("", currentName: "Sonar").message, "名称不能为空")
        XCTAssertEqual(validateFolderAlias(String(repeating: "a", count: 33), currentName: "Sonar").message, "名称不能超过 32 个字符")
        XCTAssertEqual(validateFolderAlias("a/b", currentName: "Sonar").message, "名称不能包含 / 或 \\")
        XCTAssertEqual(validateFolderAlias("a\\b", currentName: "Sonar").message, "名称不能包含 / 或 \\")
        XCTAssertEqual(validateFolderAlias("..", currentName: "Sonar").message, "名称不能为 . 或 ..")
    }

    func testFriendlyPairingError() {
        XCTAssertEqual(friendlyPairingError("claim expired"), "二维码已过期，请在电脑上重新生成二维码后再试")
        XCTAssertEqual(friendlyPairingError("HTTP 410"), "二维码已过期，请在电脑上重新生成二维码后再试")
        XCTAssertEqual(friendlyPairingError("invalid claim token"), "二维码已失效，请在电脑上重新生成二维码后再试")
        XCTAssertEqual(friendlyPairingError("Request failed: 404 not found"), "二维码已失效，请在电脑上重新生成二维码后再试")
        XCTAssertEqual(friendlyPairingError("context deadline exceeded"), "无法连接中转服务，请检查网络后重试")
        XCTAssertEqual(friendlyPairingError("dial tcp: connection refused"), "无法连接中转服务，请检查网络后重试")
        XCTAssertEqual(friendlyPairingError(""), "连接失败，请重试")
        XCTAssertEqual(friendlyPairingError("目录授权已变更"), "目录授权已变更")
        XCTAssertEqual(friendlyPairingError("boom"), "连接失败：boom")
    }

    func testFriendlyFolderError() {
        XCTAssertEqual(friendlyFolderError(""), "操作失败，请重试")
        XCTAssertEqual(friendlyFolderError("pick a storage root child"), "请选择内部存储下的子目录")
        XCTAssertEqual(friendlyFolderError("请选择子目录"), "请选择内部存储下的子目录")
        XCTAssertEqual(friendlyFolderError("invalid tree uri"), "请选择设备存储中的本地目录")
        XCTAssertEqual(friendlyFolderError("请选择本地子目录"), "请选择设备存储中的本地目录")
        XCTAssertEqual(friendlyFolderError("需要读写授权"), "需要读写权限才能共享此目录")
        XCTAssertEqual(friendlyFolderError("Permission denied"), "需要读写权限才能共享此目录")
        XCTAssertEqual(friendlyFolderError("目录授权已变更"), "目录授权已变更")
        XCTAssertEqual(friendlyFolderError("boom"), "boom")
    }

    func testPairingDetailsAndPeers() {
        let details = parsePairingDetails("{\"relayUrl\":\"https://connect.mysonar.app\",\"sessionId\":\"s1\",\"deviceName\":\"MacBook Pro\",\"platform\":\"darwin\"}")
        XCTAssertEqual(details.relayUrl, "https://connect.mysonar.app")
        XCTAssertEqual(details.sessionId, "s1")
        XCTAssertEqual(details.deviceName, "MacBook Pro")
        XCTAssertEqual(details.platform, "darwin")

        let peers = parsePeers("""
        [
          {"fingerprint":"bb","name":"beta","platform":"windows","pairedAt":200,"path":"relay","address":""},
          {"fingerprint":"aa","name":"Alpha","platform":"darwin","pairedAt":300,"path":"lan","address":"192.168.1.9"},
          {"fingerprint":"cc","name":"gamma","platform":"linux","pairedAt":200,"path":"","address":""}
        ]
        """)
        XCTAssertEqual(peers.map(\.id), ["aa", "bb", "cc"])
        XCTAssertEqual(peers[0].path, "lan")
        XCTAssertEqual(peers[0].address, "192.168.1.9")
        XCTAssertTrue(parsePeers("not json").isEmpty)
    }

    func testFormattingAndLabels() {
        XCTAssertEqual(formatPairedDate(0), "未知")
        XCTAssertEqual(formatPairedDate(1_700_000_000).count, 10)
        XCTAssertEqual(platformLabel("darwin"), "macOS")
        XCTAssertEqual(platformLabel("windows_amd64"), "Windows")
        XCTAssertEqual(platformLabel("ios"), "iOS")
        XCTAssertEqual(platformLabel("unknown"), "电脑")
        XCTAssertEqual(peerPathLabel("lan"), "局域网直连")
        XCTAssertEqual(peerPathLabel("relay"), "经中转")
        XCTAssertEqual(peerPathLabel(""), "未连接")
    }

    func testCoreShareStatusParsing() {
        let status = CoreShareStatus.parse("{\"Enabled\":true,\"State\":\"online\",\"Error\":\"\",\"InviteURL\":\"https://connect.mysonar.app/c/room#invite=abc\",\"NeedsReset\":false,\"LANAvailable\":true,\"LANAddr\":\"192.168.1.5:443\",\"LANError\":\"\"}")
        XCTAssertEqual(status.state, "online")
        XCTAssertEqual(status.inviteURL, "https://connect.mysonar.app/c/room#invite=abc")
        XCTAssertTrue(status.lanAvailable)
        XCTAssertEqual(status.lanAddr, "192.168.1.5:443")
        XCTAssertEqual(CoreShareStatus.parse("{}"), CoreShareStatus())
    }
}
