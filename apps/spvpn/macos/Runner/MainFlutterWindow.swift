import Cocoa
import FlutterMacOS

class MainFlutterWindow: NSWindow {
  private var tunnel: TunnelChannel?

  override func awakeFromNib() {
    let flutterViewController = FlutterViewController()
    let windowFrame = self.frame
    self.contentViewController = flutterViewController
    self.setFrame(windowFrame, display: true)

    RegisterGeneratedPlugins(registry: flutterViewController)
    // The "spvpn/tunnel" channel (apps/spvpn/apple/Runner/TunnelChannel.swift).
    tunnel = TunnelChannel(messenger: flutterViewController.engine.binaryMessenger)
    self.setContentSize(NSSize(width: 1100, height: 760))
    self.title = "SnatchPark VPN"

    super.awakeFromNib()
  }
}
