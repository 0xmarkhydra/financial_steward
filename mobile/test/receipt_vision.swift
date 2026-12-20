import AppKit
import Vision

// Synthetic screenshots only. Same Vision settings as the iOS photo scanner.
let samples = [
  ["Chuyển khoản thành công", "250.000 VND"],
  ["Thanh toán thành công", "Số tiền: 86.400 VND", "Phí: 1.000 VND", "Số dư: 9.000.000 VND"],
  ["Chuyển khoản thành công", "Phí: 1.000 VND", "Số dư: 9.000.000 VND"],
  ["Chuyển khoản không thành công", "250.000 VND"],
  ["Chuyển khoản thành công", "Đang xử lý", "250.000 VND"],
  ["Transfer successful", "Amount: 125,000 VND", "Balance: 900,000 VND"],
  ["Nhận tiền thành công", "+250.000 VND"],
  ["Thanh toán thành công", "25 USD", "Số dư: 800.000 VND"],
  ["Chuyển khoản thành công", "250.000 VND"],
  ["Chuyển khoản thành công", "250.000 VND", "Trả góp thẻ tín dụng"]
] + (1...10).map { ["Chuyển khoản thành công", "\(100 + $0).000 VND"] }
let texts = try samples.enumerated().map { i, sample in
  let image = NSImage(size: NSSize(width: 1080, height: 1200))
  image.lockFocus()
  let dark = i % 2 == 1
  (dark ? NSColor.black : NSColor.white).setFill()
  NSRect(origin: .zero, size: image.size).fill()
  for (index, line) in (sample + ["03/09/2025", "Mã GD: GD12345\(i)"]).enumerated() {
    (line as NSString).draw(at: NSPoint(x: 65, y: 1020-index*145),
      withAttributes: [.font: NSFont.systemFont(ofSize: 48, weight: index == 0 ? .bold : .regular),
                       .foregroundColor: dark ? NSColor.white : NSColor.black])
  }
  image.unlockFocus()
  let ocr = VNRecognizeTextRequest()
  ocr.recognitionLevel = .accurate
  if try ocr.supportedRecognitionLanguages().contains("vi-VN") {
    ocr.recognitionLanguages = ["vi-VN", "en-US"]
  }
  try VNImageRequestHandler(data: image.tiffRepresentation!).perform([ocr])
  return (ocr.results ?? []).compactMap { $0.topCandidates(1).first?.string }.joined(separator: "\n")
}
FileHandle.standardOutput.write(try JSONSerialization.data(withJSONObject: texts))
