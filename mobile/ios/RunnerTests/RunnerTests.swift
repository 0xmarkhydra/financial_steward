import Flutter
import UIKit
import UserNotifications
import XCTest
@testable import Runner

private final class FakeReminderCenter: ReminderNotificationCenter {
  var permissionValue = "authorized"
  var requests: [String: UNNotificationRequest] = [:]
  var deliveredIDs: Set<String> = []
  var holdAdd = false
  var held: (() -> Void)?
  var holdPermission = false
  var heldPermission: (() -> Void)?
  var ignoreRemovals = false
  var failureAt: Int?
  var additions = 0
  func permission(_ completion: @escaping (String) -> Void) { completion(permissionValue) }
  func requestPermission(_ completion: @escaping (Error?) -> Void) {
    let finish = { self.permissionValue = "authorized"; completion(nil) }
    if holdPermission { heldPermission = finish } else { finish() }
  }
  func pending(_ completion: @escaping ([UNNotificationRequest]) -> Void) { completion(Array(requests.values)) }
  func delivered(_ completion: @escaping ([String]) -> Void) { completion(Array(deliveredIDs)) }
  func add(_ request: UNNotificationRequest, _ completion: @escaping (Error?) -> Void) {
    additions += 1
    if additions == failureAt {
      completion(NSError(domain: "test", code: 1))
      return
    }
    let finish = { self.requests[request.identifier] = request; completion(nil) }
    if holdAdd { held = finish } else { finish() }
  }
  func removePending(_ identifiers: [String]) {
    if !ignoreRemovals { identifiers.forEach { requests.removeValue(forKey: $0) } }
  }
  func removeDelivered(_ identifiers: [String]) {
    if !ignoreRemovals { deliveredIDs.subtract(identifiers) }
  }
}

class RunnerTests: XCTestCase {
  private let session = "eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee"

  private func installFake() -> (AppDelegate, FakeReminderCenter) {
    let delegate = UIApplication.shared.delegate as! AppDelegate
    let previous = delegate.reminderCenter
    let fake = FakeReminderCenter()
    delegate.reminderCenter = fake
    addTeardownBlock { delegate.reminderCenter = previous }
    return (delegate, fake)
  }

  private func notificationCall(_ method: String, arguments: [String: Any]) -> Any? {
    guard let delegate = UIApplication.shared.delegate as? NSObject else {
      XCTFail("Application delegate is unavailable")
      return nil
    }
    let selector = NSSelectorFromString("handleReminderCall:result:")
    guard delegate.responds(to: selector) else {
      XCTFail("Notification handler is not installed")
      return nil
    }
    let completed = expectation(description: "Notification call \(method)")
    var response: Any?
    let reply: @convention(block) (Any?) -> Void = { value in
      response = value
      completed.fulfill()
    }
    var args = arguments
    if args["session"] == nil { args["session"] = session }
    _ = delegate.perform(selector, with: FlutterMethodCall(methodName: method, arguments: args), with: reply as AnyObject)
    wait(for: [completed], timeout: 5)
    return response
  }

  func testNotificationChannelRejectsInvalidOwner() {
    guard let delegate = UIApplication.shared.delegate as? NSObject else {
      return XCTFail("Application delegate is unavailable")
    }
    let selector = NSSelectorFromString("handleReminderCall:result:")
    guard delegate.responds(to: selector) else {
      return XCTFail("Notification handler is not installed")
    }
    let completed = expectation(description: "Invalid owner rejected")
    let call = FlutterMethodCall(methodName: "status", arguments: ["owner": "invalid"])
    let reply: @convention(block) (Any?) -> Void = { value in
      XCTAssertEqual((value as? FlutterError)?.code, "invalid-arguments")
      completed.fulfill()
    }
    _ = delegate.perform(selector, with: call, with: reply as AnyObject)
    wait(for: [completed], timeout: 2)
  }

  func testStatusDoesNotEnableNotifications() {
    _ = notificationCall("bind", arguments: ["owner": "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"])
    let status = notificationCall("status", arguments: [
      "owner": "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
    ]) as? [String: Any]
    XCTAssertEqual(status?["enabled"] as? Bool, false)
    XCTAssertTrue(["notDetermined", "denied", "authorized"].contains(status?["permission"] as? String ?? ""))
  }

  func testInvalidReminderIsRejectedBeforeScheduling() {
    let response = notificationCall("replace", arguments: [
      "owner": "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa",
      "reminders": [["id": "bad-id", "dueAtMs": 4070908800000 as Int64]]
    ]) as? FlutterError
    XCTAssertEqual(response?.code, "invalid-arguments")
  }

  func testClearAcknowledgesWhenNoNotificationsExist() {
    _ = notificationCall("bind", arguments: ["owner": "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"])
    let result = notificationCall("clear", arguments: [
      "owner": "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
    ]) as? Bool
    XCTAssertEqual(result, true)
  }

  func testEnableAndScheduleUseAbsoluteUTCAndGenericContent() {
    let (_, fake) = installFake()
    let owner = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
    defer { UserDefaults.standard.removeObject(forKey: "steward.reminder.enabled.\(owner)") }
    _ = notificationCall("bind", arguments: ["owner": owner])
    let enabled = notificationCall("enable", arguments: ["owner": owner]) as? [String: Any]
    XCTAssertEqual(enabled?["enabled"] as? Bool, true)
    let result = notificationCall("replace", arguments: [
      "owner": owner,
      "reminders": [["id": "cccccccc-cccc-4ccc-8ccc-cccccccccccc", "dueAtMs": 4070908800000 as Int64]]
    ]) as? Bool
    XCTAssertEqual(result, true)
    XCTAssertEqual(fake.requests.count, 1)
    guard let request = fake.requests.values.first,
          let trigger = request.trigger as? UNCalendarNotificationTrigger else {
      return XCTFail("Expected one calendar notification")
    }
    XCTAssertEqual(trigger.dateComponents.timeZone?.secondsFromGMT(), 0)
    XCTAssertEqual(trigger.nextTriggerDate(), Date(timeIntervalSince1970: 4070908800))
    XCTAssertFalse(trigger.repeats)
    XCTAssertFalse(request.content.title.isEmpty)
    XCTAssertFalse(request.content.body.isEmpty)
    XCTAssertTrue(request.content.userInfo.isEmpty)
  }

  func testRemoteHandoffCancelsLocalAndBlocksReschedulingUntilDisabled() {
    let (_, fake) = installFake()
    let owner = UUID().uuidString.lowercased()
    let args = ["owner": owner]
    XCTAssertEqual(notificationCall("bind", arguments: args) as? Bool, true)
    _ = notificationCall("enable", arguments: args)
    let rows: [String: Any] = ["owner": owner, "reminders": [
      ["id": UUID().uuidString, "dueAtMs": Int64(Date().timeIntervalSince1970 * 1000) + 60000]
    ]]
    XCTAssertEqual(notificationCall("replace", arguments: rows) as? Bool, true)
    XCTAssertEqual(fake.requests.count, 1)
    XCTAssertEqual(notificationCall("suspendLocal", arguments: args) as? Bool, true)
    XCTAssertTrue(fake.requests.isEmpty)
    let status = notificationCall("status", arguments: args) as? [String: Any]
    XCTAssertEqual(status?["remoteOnly"] as? Bool, true)
    XCTAssertEqual(status?["enabled"] as? Bool, false)
    XCTAssertEqual((notificationCall("replace", arguments: rows) as? FlutterError)?.code, "remote")
    XCTAssertEqual((notificationCall("enable", arguments: args) as? FlutterError)?.code, "remote")
    var only = rows
    only["checkInsOnly"] = true
    XCTAssertTrue(notificationCall("replace", arguments: only) is FlutterError)
    only["reminders"] = [["id": "c0ffee00-0000-4000-8000-123456789012",
                          "dueAtMs": Int64(Date().timeIntervalSince1970 * 1000) + 60000]]
    XCTAssertEqual(notificationCall("replace", arguments: only) as? Bool, true)
    XCTAssertEqual(fake.requests.count, 1)
    XCTAssertNil(notificationCall("remoteProof", arguments: args))
    XCTAssertEqual(notificationCall("disable", arguments: args) as? Bool, true)
    _ = notificationCall("enable", arguments: args)
    XCTAssertEqual(notificationCall("replace", arguments: rows) as? Bool, true)
    _ = notificationCall("clear", arguments: args)
  }

  func testEnableDeniedDoesNotActivateScheduling() {
    let (_, fake) = installFake()
    fake.permissionValue = "denied"
    let owner = "dddddddd-dddd-4ddd-8ddd-dddddddddddd"
    defer { UserDefaults.standard.removeObject(forKey: "steward.reminder.enabled.\(owner)") }
    _ = notificationCall("bind", arguments: ["owner": owner])
    let response = notificationCall("enable", arguments: ["owner": owner]) as? [String: Any]
    XCTAssertEqual(response?["permission"] as? String, "denied")
    XCTAssertEqual(response?["enabled"] as? Bool, false)
    XCTAssertTrue(fake.requests.isEmpty)
  }

  func testClearWaitsForPendingAddAndPreservesOtherOwner() {
    let (delegate, fake) = installFake()
    let owner = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
    let other = "steward.reminder.bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb.keep"
    let old = "steward.reminder.\(owner).old"
    let trigger = UNTimeIntervalNotificationTrigger(timeInterval: 3600, repeats: false)
    fake.requests[old] = UNNotificationRequest(identifier: old, content: UNMutableNotificationContent(), trigger: trigger)
    fake.requests[other] = UNNotificationRequest(identifier: other, content: UNMutableNotificationContent(), trigger: trigger)
    fake.deliveredIDs = [old, other]
    defer { UserDefaults.standard.removeObject(forKey: "steward.reminder.enabled.\(owner)") }
    _ = notificationCall("bind", arguments: ["owner": owner])
    _ = notificationCall("enable", arguments: ["owner": owner])
    fake.holdAdd = true
    let replaced = expectation(description: "Replace finished")
    let cleared = expectation(description: "Clear finished")
    var clearFinished = false
    delegate.handleReminderCall(FlutterMethodCall(methodName: "replace", arguments: [
      "owner": owner,
      "session": session,
      "reminders": [["id": "cccccccc-cccc-4ccc-8ccc-cccccccccccc", "dueAtMs": 4070908800000 as Int64]]
    ])) { _ in replaced.fulfill() }
    delegate.handleReminderCall(FlutterMethodCall(methodName: "clear", arguments: ["owner": owner, "session": session])) { _ in
      clearFinished = true
      cleared.fulfill()
    }
    XCTAssertFalse(clearFinished)
    guard let held = fake.held else { return XCTFail("Expected add to be pending") }
    held()
    wait(for: [replaced, cleared], timeout: 5)
    XCTAssertEqual(Set(fake.requests.keys), [other])
    XCTAssertEqual(fake.deliveredIDs, [other])
  }

  func testOldSessionCannotClearNewSession() {
    let (_, fake) = installFake()
    let owner = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
    let newer = "ffffffff-ffff-4fff-8fff-ffffffffffff"
    _ = notificationCall("bind", arguments: ["owner": owner])
    _ = notificationCall("enable", arguments: ["owner": owner])
    _ = notificationCall("replace", arguments: ["owner": owner, "reminders": [
      ["id": "cccccccc-cccc-4ccc-8ccc-cccccccccccc", "dueAtMs": 4070908800000 as Int64]
    ]])
    XCTAssertEqual(notificationCall("bind", arguments: ["owner": owner, "session": newer]) as? Bool, true)
    let status = notificationCall("status", arguments: ["owner": owner, "session": newer]) as? [String: Any]
    XCTAssertEqual(status?["enabled"] as? Bool, true)
    XCTAssertEqual(notificationCall("clear", arguments: ["owner": owner]) as? Bool, false)
    XCTAssertEqual(fake.requests.count, 1)
    XCTAssertEqual(notificationCall("clear", arguments: ["owner": owner, "session": newer]) as? Bool, true)
    XCTAssertTrue(fake.requests.isEmpty)
  }

  func testFailedReplacementKeepsPreviousSchedule() {
    let (_, fake) = installFake()
    let owner = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
    _ = notificationCall("bind", arguments: ["owner": owner])
    _ = notificationCall("enable", arguments: ["owner": owner])
    let old: [[String: Any]] = [["id": "cccccccc-cccc-4ccc-8ccc-cccccccccccc", "dueAtMs": 4070908800000 as Int64]]
    XCTAssertEqual(notificationCall("replace", arguments: ["owner": owner, "reminders": old]) as? Bool, true)
    let oldIDs = Set(fake.requests.keys)
    fake.failureAt = 3
    let newer: [[String: Any]] = [
      ["id": "dddddddd-dddd-4ddd-8ddd-dddddddddddd", "dueAtMs": 4070908800000 as Int64],
      ["id": "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", "dueAtMs": 4070908800000 as Int64]
    ]
    XCTAssertNotNil(notificationCall("replace", arguments: ["owner": owner, "reminders": newer]) as? FlutterError)
    XCTAssertEqual(Set(fake.requests.keys), oldIDs)
    _ = notificationCall("clear", arguments: ["owner": owner])
  }

  func testPastReminderIsSkippedWithoutLosingFutureReminder() {
    let (_, fake) = installFake()
    let owner = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
    _ = notificationCall("bind", arguments: ["owner": owner])
    _ = notificationCall("enable", arguments: ["owner": owner])
    let reminders: [[String: Any]] = [
      ["id": "dddddddd-dddd-4ddd-8ddd-dddddddddddd", "dueAtMs": 1 as Int64],
      ["id": "cccccccc-cccc-4ccc-8ccc-cccccccccccc", "dueAtMs": 4070908800000 as Int64]
    ]
    XCTAssertEqual(notificationCall("replace", arguments: ["owner": owner, "reminders": reminders]) as? Bool, true)
    XCTAssertEqual(fake.requests.count, 1)
    _ = notificationCall("clear", arguments: ["owner": owner])
  }

  func testTombstoneRecoversBeforeNewSession() {
    let (_, fake) = installFake()
    let owner = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
    let old = "steward.reminder.\(owner).old"
    let other = "steward.reminder.bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb.keep"
    let trigger = UNTimeIntervalNotificationTrigger(timeInterval: 3600, repeats: false)
    fake.requests[old] = UNNotificationRequest(identifier: old, content: UNMutableNotificationContent(), trigger: trigger)
    fake.requests[other] = UNNotificationRequest(identifier: other, content: UNMutableNotificationContent(), trigger: trigger)
    UserDefaults.standard.set("pending", forKey: "steward.reminder.cleanup.\(owner)")
    UserDefaults.standard.set(session, forKey: "steward.reminder.enabled.\(owner)")
    XCTAssertEqual(notificationCall("bind", arguments: ["owner": owner]) as? Bool, true)
    let status = notificationCall("status", arguments: ["owner": owner]) as? [String: Any]
    XCTAssertEqual(status?["enabled"] as? Bool, false)
    XCTAssertEqual(Set(fake.requests.keys), [other])
    XCTAssertNil(UserDefaults.standard.string(forKey: "steward.reminder.cleanup.\(owner)"))
  }

  func testClearCancelsInFlightEnable() {
    let (delegate, fake) = installFake()
    let owner = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
    _ = notificationCall("bind", arguments: ["owner": owner])
    fake.permissionValue = "notDetermined"
    fake.holdPermission = true
    let enabled = expectation(description: "Enable completed")
    let cleared = expectation(description: "Clear completed")
    delegate.handleReminderCall(FlutterMethodCall(methodName: "enable", arguments: ["owner": owner, "session": session])) { response in
      XCTAssertEqual((response as? FlutterError)?.code, "stale-session")
      enabled.fulfill()
    }
    delegate.handleReminderCall(FlutterMethodCall(methodName: "clear", arguments: ["owner": owner, "session": session])) { response in
      XCTAssertEqual(response as? Bool, true)
      cleared.fulfill()
    }
    XCTAssertNotNil(UserDefaults.standard.string(forKey: "steward.reminder.cleanup.\(owner)"))
    guard let finish = fake.heldPermission else { return XCTFail("Expected permission request") }
    finish()
    wait(for: [enabled, cleared], timeout: 5)
    XCTAssertNil(UserDefaults.standard.string(forKey: "steward.reminder.enabled.\(owner)"))
  }

  func testCleanupIsRetriedWhenRemovalCannotBeConfirmed() {
    let (_, fake) = installFake()
    let owner = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
    let old = "steward.reminder.\(owner).old"
    let trigger = UNTimeIntervalNotificationTrigger(timeInterval: 3600, repeats: false)
    fake.requests[old] = UNNotificationRequest(identifier: old, content: UNMutableNotificationContent(), trigger: trigger)
    _ = notificationCall("bind", arguments: ["owner": owner])
    fake.ignoreRemovals = true
    let error = notificationCall("clear", arguments: ["owner": owner]) as? FlutterError
    XCTAssertEqual(error?.code, "cleanup-pending")
    XCTAssertNotNil(UserDefaults.standard.string(forKey: "steward.reminder.cleanup.\(owner)"))
    fake.ignoreRemovals = false
    XCTAssertEqual(notificationCall("bind", arguments: ["owner": owner]) as? Bool, true)
    XCTAssertTrue(fake.requests.isEmpty)
    XCTAssertNil(UserDefaults.standard.string(forKey: "steward.reminder.cleanup.\(owner)"))
  }

  func testInterruptedBatchRecoveryCannotRemoveOtherOwner() {
    let (_, fake) = installFake()
    let owner = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
    let prefix = "steward.reminder.\(owner).batch."
    let old = "steward.reminder.\(owner).old"
    let newer = prefix + "new"
    let other = "steward.reminder.bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb.keep"
    let trigger = UNTimeIntervalNotificationTrigger(timeInterval: 3600, repeats: false)
    for id in [old, newer, other] {
      fake.requests[id] = UNNotificationRequest(identifier: id, content: UNMutableNotificationContent(), trigger: trigger)
    }
    UserDefaults.standard.set(["phase": "installing", "prefix": prefix], forKey: "steward.reminder.batch.\(owner)")
    XCTAssertEqual(notificationCall("bind", arguments: ["owner": owner]) as? Bool, true)
    XCTAssertEqual(Set(fake.requests.keys), [old, other])
    fake.requests[newer] = UNNotificationRequest(identifier: newer, content: UNMutableNotificationContent(), trigger: trigger)
    UserDefaults.standard.set(["phase": "committed", "prefix": prefix, "obsolete": [old, other]], forKey: "steward.reminder.batch.\(owner)")
    XCTAssertEqual(notificationCall("bind", arguments: ["owner": owner]) as? Bool, true)
    XCTAssertEqual(Set(fake.requests.keys), [newer, other])
    _ = notificationCall("clear", arguments: ["owner": owner])
  }

  func testCapacityFailureKeepsPreviousRequests() {
    let (_, fake) = installFake()
    let owner = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
    let trigger = UNTimeIntervalNotificationTrigger(timeInterval: 3600, repeats: false)
    for index in 0..<64 {
      let id = "steward.reminder.\(owner).old.\(index)"
      fake.requests[id] = UNNotificationRequest(identifier: id, content: UNMutableNotificationContent(), trigger: trigger)
    }
    let original = Set(fake.requests.keys)
    _ = notificationCall("bind", arguments: ["owner": owner])
    _ = notificationCall("enable", arguments: ["owner": owner])
    let response = notificationCall("replace", arguments: ["owner": owner, "reminders": [
      ["id": "cccccccc-cccc-4ccc-8ccc-cccccccccccc", "dueAtMs": 4070908800000 as Int64]
    ]]) as? FlutterError
    XCTAssertEqual(response?.code, "capacity")
    XCTAssertEqual(Set(fake.requests.keys), original)
    _ = notificationCall("clear", arguments: ["owner": owner])
  }

  func testForegroundPresentationOnlyHandlesOurNotifications() {
    let delegate = UIApplication.shared.delegate as! AppDelegate
    XCTAssertTrue(UNUserNotificationCenter.current().delegate === delegate)
    var options: UNNotificationPresentationOptions = []
    let handled = delegate.presentReminderInForeground("steward.reminder.aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa.test") {
      options = $0
    }
    XCTAssertTrue(handled)
    XCTAssertTrue(options.contains(.sound))
    if #available(iOS 14.0, *) { XCTAssertTrue(options.contains(.banner)) }
    else { XCTAssertTrue(options.contains(.alert)) }
    var called = false
    XCTAssertFalse(delegate.presentReminderInForeground("another.plugin") { _ in called = true })
    XCTAssertFalse(called)
  }

  func testReceiptKeepsOriginalPixelsAndAppliesPhotoOrientation() throws {
    let format = UIGraphicsImageRendererFormat()
    format.scale = 1
    let image = UIGraphicsImageRenderer(size: CGSize(width: 600, height: 1300), format: format)
      .image { $0.fill(CGRect(x: 0, y: 0, width: 600, height: 1300)) }
    let png = try XCTUnwrap(image.pngData())
    let jpeg = try XCTUnwrap(image.jpegData(compressionQuality: 1))
    XCTAssertEqual(AppDelegate.receiptBytes(png, orientation: .up), png)
    XCTAssertEqual(AppDelegate.receiptBytes(jpeg, orientation: .up), jpeg)
    let rotated = try XCTUnwrap(AppDelegate.receiptBytes(png, orientation: .right))
    XCTAssertEqual(UIImage(data: rotated)?.size, CGSize(width: 1300, height: 600))
    XCTAssertNil(AppDelegate.receiptBytes(Data([1, 2, 3]), orientation: .up))
  }

}
