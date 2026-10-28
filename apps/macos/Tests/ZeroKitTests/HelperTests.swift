import XCTest
@testable import ZeroKit
final class ArtworkTests:XCTestCase {
 func testRejectsForeignArtworkHosts(){XCTAssertFalse(Artwork.allowed(URL(string:"https://localhost/image/x")!));XCTAssertFalse(Artwork.allowed(URL(string:"http://i.scdn.co/image/x")!));XCTAssertTrue(Artwork.allowed(URL(string:"https://i.scdn.co/image/ab123")!))}
 func testRejectsInvalidImage(){XCTAssertNil(Artwork.rgb565(Data("not an image".utf8)))}
}
final class BassFilterTests:XCTestCase {
 func testBassBandRejectsHighFrequency(){
  func energy(_ hz:Double)->Double{var filter=BassFilter(sampleRate:48000);var sum=0.0;for i in 0..<48000{let v=filter.sample(Float(sin(2*Double.pi*hz*Double(i)/48000)),channel:0);if i>1000{sum+=Double(v*v)}};return sum}
  XCTAssertGreaterThan(energy(100),energy(2000)*16)
 }
}
