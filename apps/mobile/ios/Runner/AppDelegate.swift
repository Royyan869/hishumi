import Flutter
import UIKit
import GoogleMaps
import CoreLocation

@main
@objc class AppDelegate: FlutterAppDelegate {
  override func application(
    _ application: UIApplication,
    didFinishLaunchingWithOptions launchOptions: [UIApplication.LaunchOptionsKey: Any]?
  ) -> Bool {
    // Google Maps SDK must be initialised before any map widget renders, and
    // before the picker's native platform view is created. The key is a
    // client-restricted key delivered by the build (Info.plist `GMSApiKey`),
    // never a backend secret. When it is absent the map surfaces degrade to
    // their documented state instead of crashing the app.
    if let mapsKey = Bundle.main.object(forInfoDictionaryKey: "GMSApiKey") as? String,
       !mapsKey.isEmpty,
       !mapsKey.contains("YOUR_"),
       !mapsKey.contains("$(") {
      GMSServices.provideAPIKey(mapsKey)
    }

    GeneratedPluginRegistrant.register(with: self)
    return super.application(application, didFinishLaunchingWithOptions: launchOptions)
  }
}
