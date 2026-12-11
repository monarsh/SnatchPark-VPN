// The "spvpn/tunnel" channel for iOS and macOS: the same methods as Android.
// Sign-in runs the Go core in the app; the tunnel runs in the packet tunnel
// extension (NETunnelProviderManager).
import Foundation
import NetworkExtension
import Spvpncore
#if os(iOS)
import Flutter
import UIKit
#else
import FlutterMacOS
#endif

final class TunnelChannel {
    private let channel: FlutterMethodChannel
    private var manager: NETunnelProviderManager?

    init(messenger: FlutterBinaryMessenger) {
        channel = FlutterMethodChannel(name: "spvpn/tunnel", binaryMessenger: messenger)
        channel.setMethodCallHandler { [weak self] call, result in
            self?.handle(call, result)
        }
    }

    private var extensionID: String { (Bundle.main.bundleIdentifier ?? "com.snatchpark.spvpn") + ".PacketTunnel" }

    private static var deviceName: String {
        #if os(iOS)
        return UIDevice.current.name
        #else
        return Host.current().localizedName ?? ""
        #endif
    }

    private func fail(_ result: @escaping FlutterResult, _ msg: String) {
        DispatchQueue.main.async { result(FlutterError(code: "spvpn", message: msg, details: nil)) }
    }

    private func handle(_ call: FlutterMethodCall, _ result: @escaping FlutterResult) {
        let dir = SharedStore.stateDir()
        let args = call.arguments as? [String: Any] ?? [:]
        switch call.method {
        case "platform": result(SharedStore.osName)
        case "version": result(MobileVersion())
        case "isEnrolled": result(MobileIsEnrolled(dir))
        case "server": result(MobileServer(dir))
        case "login":
            let server = args["server"] as? String ?? ""
            let key = args["authkey"] as? String ?? ""
            var host = args["hostname"] as? String ?? ""
            if host.isEmpty { host = Self.deviceName }
            DispatchQueue.global().async {
                var err: NSError?
                let out = MobileLogin(dir, server, key, host, SharedStore.osName, &err)
                if let err = err { return self.fail(result, err.localizedDescription) }
                DispatchQueue.main.async { result(out) }
            }
        case "logout":
            stopTunnel()
            var err: NSError?
            _ = MobileLogout(dir, &err)
            if let err = err { return fail(result, err.localizedDescription) }
            result(nil)
        case "connect": connect(result)
        case "disconnect":
            stopTunnel()
            result(nil)
        case "status": status(result)
        case "logs": message("logs") { result($0 ?? "") }
        case "netcheck":
            let pub = args["public"] as? Bool ?? true
            DispatchQueue.global().async {
                let out = MobileNetcheck(dir, pub)
                DispatchQueue.main.async { result(out) }
            }
        default: result(FlutterMethodNotImplemented)
        }
    }

    /// Loads (or makes) the VPN configuration of this app.
    private func loadManager(_ done: @escaping (NETunnelProviderManager?, Error?) -> Void) {
        if let m = manager { return done(m, nil) }
        NETunnelProviderManager.loadAllFromPreferences { managers, error in
            let m = managers?.first(where: {
                ($0.protocolConfiguration as? NETunnelProviderProtocol)?.providerBundleIdentifier == self.extensionID
            })
            self.manager = m
            done(m, error)
        }
    }

    private func connect(_ result: @escaping FlutterResult) {
        loadManager { existing, _ in
            let m = existing ?? NETunnelProviderManager()
            let proto = NETunnelProviderProtocol()
            proto.providerBundleIdentifier = self.extensionID
            let server = MobileServer(SharedStore.stateDir())
            proto.serverAddress = server.isEmpty ? "SnatchPark VPN" : server
            m.protocolConfiguration = proto
            m.localizedDescription = "SnatchPark VPN"
            m.isEnabled = true
            // The first save shows the "Add VPN configuration" question.
            m.saveToPreferences { error in
                if let error = error as NSError? {
                    if error.domain == NEVPNErrorDomain, error.code == NEVPNError.configurationReadWriteFailed.rawValue {
                        return DispatchQueue.main.async { result(false) } // the user said no
                    }
                    return self.fail(result, error.localizedDescription)
                }
                m.loadFromPreferences { _ in
                    self.manager = m
                    do {
                        try m.connection.startVPNTunnel()
                        DispatchQueue.main.async { result(true) }
                    } catch {
                        self.fail(result, error.localizedDescription)
                    }
                }
            }
        }
    }

    private func stopTunnel() {
        loadManager { m, _ in m?.connection.stopVPNTunnel() }
    }

    /// Sends a message to the running extension.
    private func message(_ text: String, _ done: @escaping (String?) -> Void) {
        loadManager { m, _ in
            guard let session = m?.connection as? NETunnelProviderSession,
                  [.connected, .connecting, .reasserting].contains(session.status) else {
                return DispatchQueue.main.async { done(nil) }
            }
            do {
                try session.sendProviderMessage(text.data(using: .utf8)!) { data in
                    let s = data.flatMap { String(data: $0, encoding: .utf8) }
                    DispatchQueue.main.async { done(s) }
                }
            } catch {
                DispatchQueue.main.async { done(nil) }
            }
        }
    }

    /// Status JSON in the core/mobile form: {"running","error","version","status"}.
    private func status(_ result: @escaping FlutterResult) {
        message("status") { reply in
            if let reply = reply, !reply.isEmpty { return result(reply) }
            let st = self.manager?.connection.status ?? .invalid
            let running = [.connected, .connecting, .reasserting].contains(st)
            let out: [String: Any] = ["running": running, "error": "", "version": MobileVersion()]
            let data = (try? JSONSerialization.data(withJSONObject: out)) ?? Data()
            result(String(data: data, encoding: .utf8) ?? "{}")
        }
    }
}
