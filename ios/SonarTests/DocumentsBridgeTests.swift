import XCTest
import Darwin
@testable import Sonar

final class DocumentsBridgeTests: XCTestCase {
    private var suiteName: String!
    private var defaults: UserDefaults!
    private var tempRoot: URL!
    private var builtInURL: URL!
    private var bridge: DocumentsBridge!

    override func setUp() {
        super.setUp()
        suiteName = "SonarTests-\(UUID().uuidString)"
        defaults = UserDefaults(suiteName: suiteName)!
        tempRoot = FileManager.default.temporaryDirectory.appendingPathComponent("SonarTests-\(UUID().uuidString)", isDirectory: true)
        builtInURL = tempRoot.appendingPathComponent("Documents", isDirectory: true)
        try? FileManager.default.createDirectory(at: tempRoot, withIntermediateDirectories: true)
        bridge = DocumentsBridge(defaults: defaults, builtInURL: builtInURL)
    }

    override func tearDown() {
        bridge = nil
        defaults.removePersistentDomain(forName: suiteName)
        try? FileManager.default.removeItem(at: tempRoot)
        super.tearDown()
    }

    private func decodeArray(_ json: String) throws -> [[String: Any]] {
        let data = try XCTUnwrap(json.data(using: .utf8))
        return try XCTUnwrap(JSONSerialization.jsonObject(with: data) as? [[String: Any]])
    }

    private func decodeObject(_ json: String) throws -> [String: Any] {
        let data = try XCTUnwrap(json.data(using: .utf8))
        return try XCTUnwrap(JSONSerialization.jsonObject(with: data) as? [String: Any])
    }

    func testBuiltInFolderDefaults() {
        let folders = bridge.snapshot()
        XCTAssertEqual(folders.count, 1)
        XCTAssertEqual(folders[0].name, "Sonar")
        XCTAssertTrue(folders[0].isBuiltIn)
        XCTAssertTrue(folders[0].allowed)
        XCTAssertFalse(folders[0].shared)
        XCTAssertEqual(try decodeArray(bridge.listJSON("/")).count, 0)
    }

    func testRenameValidationAndUpdates() throws {
        XCTAssertThrowsError(try bridge.renameFolder(id: "built-in", newName: ""))
        XCTAssertThrowsError(try bridge.renameFolder(id: "built-in", newName: String(repeating: "x", count: 33)))
        XCTAssertThrowsError(try bridge.renameFolder(id: "built-in", newName: "a/b"))
        try bridge.renameFolder(id: "built-in", newName: "Phone Files")
        let folder = bridge.snapshot()[0]
        XCTAssertEqual(folder.name, "Phone Files")
        XCTAssertEqual(try bridge.accessVersion("/Phone Files"), 2)

        try bridge.setShared(id: "built-in", enabled: true)
        let roots = try decodeArray(bridge.listJSON("/"))
        XCTAssertEqual(roots.count, 1)
        XCTAssertEqual(roots[0]["name"] as? String, "Phone Files")
        XCTAssertEqual(roots[0]["path"] as? String, "/Phone Files")
        XCTAssertEqual(roots[0]["isDir"] as? Bool, true)
    }

    func testListStatAndReadDescriptor() throws {
        try bridge.setShared(id: "built-in", enabled: true)
        let fileURL = builtInURL.appendingPathComponent("hello.txt")
        try Data("hello sonar".utf8).write(to: fileURL)
        let hiddenURL = builtInURL.appendingPathComponent(".secret")
        try Data("hidden".utf8).write(to: hiddenURL)
        let dirURL = builtInURL.appendingPathComponent("Sub")
        try FileManager.default.createDirectory(at: dirURL, withIntermediateDirectories: true)

        let entries = try decodeArray(bridge.listJSON("/Sonar"))
        let byName = Dictionary(uniqueKeysWithValues: entries.compactMap { item -> (String, [String: Any])? in
            guard let name = item["name"] as? String else { return nil }
            return (name, item)
        })
        XCTAssertEqual(byName["hello.txt"]?["isDir"] as? Bool, false)
        XCTAssertEqual(byName["hello.txt"]?["size"] as? Int, 11)
        XCTAssertEqual(byName["hello.txt"]?["ext"] as? String, ".txt")
        XCTAssertEqual(byName["hello.txt"]?["mimeType"] as? String, "text/plain")
        XCTAssertEqual(byName[".secret"]?["isHidden"] as? Bool, true)
        XCTAssertEqual(byName["Sub"]?["isDir"] as? Bool, true)

        let stat = try decodeObject(bridge.statJSON("/Sonar/hello.txt"))
        XCTAssertEqual(stat["name"] as? String, "hello.txt")
        XCTAssertEqual(stat["path"] as? String, "/Sonar/hello.txt")

        let fd = try bridge.openReadFD("/Sonar/hello.txt")
        XCTAssertGreaterThanOrEqual(fd, 0)
        Darwin.close(Int32(fd))

        XCTAssertThrowsError(try bridge.listJSON("/Sonar/../escape"))
        XCTAssertThrowsError(try bridge.listJSON("/Sonar/Sub"))
        XCTAssertThrowsError(try bridge.openReadFD("/Sonar/Sub"))
        XCTAssertThrowsError(try bridge.openReadFD("/Sonar/missing.txt"))
    }

    func testCreateRenameDeleteAndSave() throws {
        try bridge.setShared(id: "built-in", enabled: true)
        try bridge.makeDirectory("/Sonar/NewFolder")
        XCTAssertTrue(FileManager.default.fileExists(atPath: builtInURL.appendingPathComponent("NewFolder").path))

        let staging = tempRoot.appendingPathComponent("staging-upload.bin")
        let payload = Data(repeating: 0x5A, count: 512 * 1024 + 17)
        try payload.write(to: staging)
        try bridge.saveNewFile("/Sonar/NewFolder/upload.bin", stagingFile: staging.path, access: nil)
        XCTAssertEqual(try Data(contentsOf: builtInURL.appendingPathComponent("NewFolder/upload.bin")), payload)
        XCTAssertThrowsError(try bridge.saveNewFile("/Sonar/NewFolder/upload.bin", stagingFile: staging.path, access: nil))

        try bridge.renameDocument("/Sonar/NewFolder/upload.bin", newPath: "/Sonar/NewFolder/renamed.bin")
        XCTAssertFalse(FileManager.default.fileExists(atPath: builtInURL.appendingPathComponent("NewFolder/upload.bin").path))
        XCTAssertTrue(FileManager.default.fileExists(atPath: builtInURL.appendingPathComponent("NewFolder/renamed.bin").path))
        XCTAssertThrowsError(try bridge.renameDocument("/Sonar/NewFolder/renamed.bin", newPath: "/Sonar/Other/renamed.bin"))

        try bridge.deleteFile("/Sonar/NewFolder/renamed.bin")
        XCTAssertFalse(FileManager.default.fileExists(atPath: builtInURL.appendingPathComponent("NewFolder/renamed.bin").path))
        XCTAssertThrowsError(try bridge.deleteFile("/Sonar/NewFolder"))
    }

    func testExternalFolderOverlapAndRemoval() throws {
        let ext = tempRoot.appendingPathComponent("External", isDirectory: true)
        let child = ext.appendingPathComponent("Child", isDirectory: true)
        try FileManager.default.createDirectory(at: child, withIntermediateDirectories: true)
        let added = try bridge.addFolder(at: ext)
        XCTAssertFalse(added.isBuiltIn)
        XCTAssertTrue(added.allowed)
        XCTAssertFalse(added.shared)
        XCTAssertEqual(added.name, "External")
        let addedChild = try bridge.addFolder(at: child)
        XCTAssertEqual(addedChild.name, "Child")

        try bridge.setShared(id: added.id, enabled: true)
        XCTAssertThrowsError(try bridge.setShared(id: addedChild.id, enabled: true))
        try bridge.setShared(id: added.id, enabled: false)
        XCTAssertNoThrow(try bridge.setShared(id: addedChild.id, enabled: true))

        try bridge.removeFolder(id: addedChild.id)
        XCTAssertEqual(bridge.snapshot().count, 2)
        XCTAssertFalse(bridge.snapshot().contains { $0.id == addedChild.id })
        XCTAssertThrowsError(try bridge.removeFolder(id: "built-in"))
    }
}
