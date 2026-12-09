// Packet tunnel extension (iOS and macOS): runs the Go core (core/mobile)
// on the utun of this extension. The app talks to it with provider messages
// "status" and "logs".
import Foundation
import NetworkExtension
import os.log
import Spvpncore

class PacketTunnelProvider: NEPacketTunnelProvider {
    private var platform: TunnelPlatform?

    override func startTunnel(options: [String: NSObject]?, completionHandler: @escaping (Error?) -> Void) {
        let p = TunnelPlatform(provider: self)
        platform = p
        MobileUseUTUNHeader(true)
        var err: NSError?
        // An empty host name keeps the name given at sign-in.
        if !MobileStart(SharedStore.stateDir(), "", SharedStore.osName, p, &err) {
            completionHandler(err ?? NSError(domain: "spvpn", code: 1,
                                             userInfo: [NSLocalizedDescriptionKey: "the core did not start"]))
            return
        }
        completionHandler(nil)
    }

    override func stopTunnel(with reason: NEProviderStopReason, completionHandler: @escaping () -> Void) {
        MobileStop()
        platform = nil
        completionHandler()
    }

    override func handleAppMessage(_ messageData: Data, completionHandler: ((Data?) -> Void)?) {
        let reply: String
        switch String(data: messageData, encoding: .utf8) ?? "" {
        case "status": reply = MobileStatus()
        case "logs": reply = MobileLogs()
        default: reply = ""
        }
        completionHandler?(reply.data(using: .utf8))
    }

    /// The utun descriptor of this extension.
    var tunnelFileDescriptor: Int32? { UTUN.findDescriptor() }
}

/// The part of the OS that the Go core calls (mobile.Platform).
final class TunnelPlatform: NSObject, MobilePlatformProtocol {
    private weak var provider: PacketTunnelProvider?
    private let logger = OSLog(subsystem: "com.snatchpark.spvpn", category: "tunnel")

    init(provider: PacketTunnelProvider) {
        self.provider = provider
    }

    // Sockets of a packet tunnel extension do not go into the tunnel.
    func protect(_ fd: Int32) -> Bool { true }

    func log(_ line: String?) {
        os_log("%{public}@", log: logger, type: .info, line ?? "")
    }

    /// Applies {"address","routes","mtu"} and returns a copy of the utun descriptor.
    func configure(_ configJSON: String?) -> Int32 {
        guard let provider = provider,
              let data = configJSON?.data(using: .utf8),
              let cfg = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
              let address = cfg["address"] as? String,
              let (ip, _) = CIDR.parse(address) else { return -1 }
        let routes = (cfg["routes"] as? [String] ?? []).compactMap(CIDR.parse)
        let mtu = cfg["mtu"] as? Int ?? 1280

        let settings = NEPacketTunnelNetworkSettings(tunnelRemoteAddress: "127.0.0.1")
        let v4 = NEIPv4Settings(addresses: [ip], subnetMasks: ["255.255.255.255"])
        v4.includedRoutes = routes.map { NEIPv4Route(destinationAddress: $0.0, subnetMask: CIDR.mask($0.1)) }
        settings.ipv4Settings = v4
        settings.mtu = NSNumber(value: mtu)

        let done = DispatchSemaphore(value: 0)
        var failed: Error?
        provider.setTunnelNetworkSettings(settings) { error in
            failed = error
            done.signal()
        }
        if done.wait(timeout: .now() + 15) == .timedOut || failed != nil {
            self.log("set tunnel settings: \(failed?.localizedDescription ?? "timeout")")
            return -1
        }
        guard let fd = provider.tunnelFileDescriptor else {
            self.log("utun descriptor not found")
            return -1
        }
        // The Go core owns (and closes) its copy.
        return dup(fd)
    }
}

enum CIDR {
    /// "100.64.0.0/16" -> ("100.64.0.0", 16)
    static func parse(_ s: String) -> (String, Int)? {
        let parts = s.split(separator: "/")
        guard let ip = parts.first else { return nil }
        let bits = parts.count > 1 ? Int(parts[1]) ?? 32 : 32
        guard (0...32).contains(bits) else { return nil }
        return (String(ip), bits)
    }

    /// 16 -> "255.255.0.0"
    static func mask(_ bits: Int) -> String {
        let m: UInt32 = bits == 0 ? 0 : ~UInt32(0) << UInt32(32 - bits)
        return [24, 16, 8, 0].map { String((m >> UInt32($0)) & 0xff) }.joined(separator: ".")
    }
}

/// Finds the utun descriptor: the socket whose peer is the utun kernel
/// control. The structs are written by hand: the iOS SDK has no
/// sys/kern_control.h.
enum UTUN {
    private static let afSystem: UInt8 = 32 // AF_SYSTEM
    private static let ctlIOCGInfo: UInt = 0xC064_4E03 // _IOWR('N', 3, struct ctl_info)

    static func findDescriptor() -> Int32? {
        // struct ctl_info { u_int32_t ctl_id; char ctl_name[96]; }
        var info = [UInt8](repeating: 0, count: 100)
        let name = Array("com.apple.net.utun_control".utf8)
        info.replaceSubrange(4..<(4 + name.count), with: name)
        var ctlID: UInt32 = 0
        for fd: Int32 in 0...1024 {
            // struct sockaddr_ctl: len, family, sysaddr(2), id(4), unit(4), reserved(20)
            var addr = [UInt8](repeating: 0, count: 32)
            var len = socklen_t(addr.count)
            let rc = addr.withUnsafeMutableBytes { buf in
                getpeername(fd, buf.baseAddress!.assumingMemoryBound(to: sockaddr.self), &len)
            }
            if rc != 0 || addr[1] != afSystem { continue }
            if ctlID == 0 {
                let r = info.withUnsafeMutableBytes { ioctl(fd, ctlIOCGInfo, $0.baseAddress!) }
                if r != 0 { continue }
                ctlID = info.withUnsafeBytes { $0.load(as: UInt32.self) }
            }
            let id = addr.withUnsafeBytes { $0.load(fromByteOffset: 4, as: UInt32.self) }
            if id == ctlID { return fd }
        }
        return nil
    }
}
