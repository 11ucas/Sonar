import XCTest

final class SonarUITests: XCTestCase {
    func testTabsOfflineHomeAndInviteSheet() {
        let app = XCUIApplication()
        app.launchArguments = ["-uiTestingReset", "YES"]
        app.launch()

        XCTAssertTrue(app.tabBars.buttons["连接"].waitForExistence(timeout: 20))
        XCTAssertTrue(app.buttons["scanButton"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.buttons["inviteButton"].exists)

        app.tabBars.buttons["目录"].tap()
        XCTAssertTrue(app.buttons["addFolderButton"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.staticTexts["Sonar"].exists)
        XCTAssertTrue(app.staticTexts["已授权 1 个 · 已共享 0 个"].exists)

        app.tabBars.buttons["设置"].tap()
        XCTAssertTrue(app.staticTexts["设备名称"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.staticTexts["中转服务"].exists)

        app.tabBars.buttons["连接"].tap()
        XCTAssertTrue(app.buttons["inviteButton"].waitForExistence(timeout: 5))
        app.buttons["inviteButton"].tap()
        XCTAssertTrue(app.staticTexts["让电脑连接这台手机"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.buttons["去目录开启"].waitForExistence(timeout: 5))
        app.buttons["去目录开启"].tap()
        XCTAssertTrue(app.buttons["addFolderButton"].waitForExistence(timeout: 5))
    }
}
