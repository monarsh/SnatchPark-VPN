import Flutter
import UIKit

@main
@objc class AppDelegate: FlutterAppDelegate, FlutterImplicitEngineDelegate {
  private var tunnel: TunnelChannel?

  override func application(
    _ application: UIApplication,
    didFinishLaunchingWithOptions launchOptions: [UIApplication.LaunchOptionsKey: Any]?
  ) -> Bool {
    return super.application(application, didFinishLaunchingWithOptions: launchOptions)
  }

  func didInitializeImplicitFlutterEngine(_ engineBridge: FlutterImplicitEngineBridge) {
    GeneratedPluginRegistrant.register(with: engineBridge.pluginRegistry)
    // The "spvpn/tunnel" channel (apps/spvpn/apple/Runner/TunnelChannel.swift).
    if let registrar = engineBridge.pluginRegistry.registrar(forPlugin: "SpvpnTunnel") {
      tunnel = TunnelChannel(messenger: registrar.messenger())
    }
  }
}
