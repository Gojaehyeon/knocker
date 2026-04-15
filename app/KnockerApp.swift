// Knocker menu bar app (v0.2)
//
// Single-bundle macOS 13+ app. On first launch the user clicks "enable helper"
// which calls SMAppService.daemon.register() — macOS presents the native
// approval flow via System Settings → Login Items & Extensions. From then on
// a privileged LaunchDaemon (our bundled Go binary) runs as root at boot and
// serves http://127.0.0.1:8765. The menu bar app is a normal user process
// that polls /state and POSTs /config.

import Cocoa
import ServiceManagement

let kHelperLabel     = "com.tntlabgo.knocker.helper"
let kHelperPlistName = "com.tntlabgo.knocker.helper.plist"
let kHelperURL       = "http://127.0.0.1:8765"

final class AppDelegate: NSObject, NSApplicationDelegate {
    private var statusItem: NSStatusItem!
    private var pollTimer: Timer?
    private var helperService: SMAppService!

    // Menu item tags — used to mutate items in place without rebuilding.
    private let tagStatus  = 1
    private let tagEnable  = 2
    private let tagLastTap = 3
    private let tagFire    = 4
    private let tagSens    = 5
    private let tagLat     = 6
    private let tagDisable = 7

    private var lastEventCount = 0
    private var fireOn = false
    private var daemonOnline = false

    // Menu bar icon glyphs. Kept as monospaced unicode so no asset pipeline.
    private let iconIdle    = "◆"
    private let iconOffline = "◇"
    private let iconLeft    = "◀"
    private let iconRight   = "▶"
    private let iconCenter  = "●"

    // MARK: - App lifecycle

    func applicationDidFinishLaunching(_ notification: Notification) {
        helperService = SMAppService.daemon(plistName: kHelperPlistName)

        statusItem = NSStatusBar.system.statusItem(withLength: NSStatusItem.variableLength)
        if let button = statusItem.button {
            button.title = iconOffline
            button.font = NSFont.monospacedSystemFont(ofSize: 14, weight: .regular)
            button.toolTip = "knocker"
        }
        buildMenu()
        startPolling()
    }

    // MARK: - Menu

    private func buildMenu() {
        let menu = NSMenu()
        menu.autoenablesItems = false

        let title = NSMenuItem(title: "knocker", action: nil, keyEquivalent: "")
        title.isEnabled = false
        menu.addItem(title)

        let status = NSMenuItem(title: "status: starting…", action: nil, keyEquivalent: "")
        status.tag = tagStatus
        status.isEnabled = false
        menu.addItem(status)

        let enable = NSMenuItem(title: "enable helper…",
                                action: #selector(enableHelper),
                                keyEquivalent: "")
        enable.target = self
        enable.tag = tagEnable
        menu.addItem(enable)

        menu.addItem(.separator())

        let last = NSMenuItem(title: "last tap: —", action: nil, keyEquivalent: "")
        last.tag = tagLastTap
        last.isEnabled = false
        menu.addItem(last)

        let fire = NSMenuItem(title: "fire actions  (off)",
                              action: #selector(toggleFire),
                              keyEquivalent: "")
        fire.target = self
        fire.tag = tagFire
        menu.addItem(fire)

        // Sensitivity submenu (7 presets).
        let sens = NSMenuItem(title: "sensitivity  (—)", action: nil, keyEquivalent: "")
        sens.tag = tagSens
        let sensSub = NSMenu()
        for v in [0.08, 0.12, 0.15, 0.18, 0.22, 0.28, 0.35] {
            let it = NSMenuItem(title: String(format: "%.2f g", v),
                                action: #selector(setSensitivity(_:)),
                                keyEquivalent: "")
            it.target = self
            it.representedObject = v
            sensSub.addItem(it)
        }
        sens.submenu = sensSub
        menu.addItem(sens)

        // Lateral threshold submenu (7 presets).
        let lat = NSMenuItem(title: "lateral threshold  (—)", action: nil, keyEquivalent: "")
        lat.tag = tagLat
        let latSub = NSMenu()
        for v in [0.02, 0.04, 0.06, 0.08, 0.12, 0.16, 0.20] {
            let it = NSMenuItem(title: String(format: "%.2f", v),
                                action: #selector(setLateral(_:)),
                                keyEquivalent: "")
            it.target = self
            it.representedObject = v
            latSub.addItem(it)
        }
        lat.submenu = latSub
        menu.addItem(lat)

        menu.addItem(.separator())

        let fireL = NSMenuItem(title: "test fire: left",
                               action: #selector(testFireLeft),
                               keyEquivalent: "")
        fireL.target = self
        menu.addItem(fireL)
        let fireR = NSMenuItem(title: "test fire: right",
                               action: #selector(testFireRight),
                               keyEquivalent: "")
        fireR.target = self
        menu.addItem(fireR)

        menu.addItem(.separator())

        let dash = NSMenuItem(title: "open dashboard…",
                              action: #selector(openDashboard),
                              keyEquivalent: "d")
        dash.target = self
        menu.addItem(dash)

        let settings = NSMenuItem(title: "open Login Items settings…",
                                  action: #selector(openLoginItems),
                                  keyEquivalent: "")
        settings.target = self
        menu.addItem(settings)

        let disable = NSMenuItem(title: "disable helper",
                                 action: #selector(disableHelper),
                                 keyEquivalent: "")
        disable.target = self
        disable.tag = tagDisable
        menu.addItem(disable)

        menu.addItem(.separator())

        let quit = NSMenuItem(title: "quit knocker",
                              action: #selector(NSApplication.terminate(_:)),
                              keyEquivalent: "q")
        menu.addItem(quit)

        statusItem.menu = menu
    }

    // MARK: - SMAppService

    @objc private func enableHelper() {
        let before = helperService.status
        if before == .enabled {
            showAlert("already enabled",
                      "The knocker helper is already registered and running.")
            return
        }

        do {
            try helperService.register()
        } catch {
            showAlert("couldn't register helper",
                      """
                      \(error.localizedDescription)

                      Try: System Settings → General → Login Items & Extensions, \
                      find "Knocker" and toggle it on.
                      """,
                      openSettings: true)
            return
        }

        let after = helperService.status
        switch after {
        case .enabled:
            showAlert("helper enabled",
                      "The knocker helper is now running as a LaunchDaemon. Tap the palmrest to test!")
        case .requiresApproval:
            showAlert("approval needed",
                      """
                      macOS is asking you to approve the knocker helper.

                      Open System Settings → General → Login Items & Extensions \
                      and toggle "Knocker" on.
                      """,
                      openSettings: true)
        default:
            showAlert("status: \(statusName(after))",
                      "Unexpected state. Check Console.app for 'knocker' if it does not start.",
                      openSettings: true)
        }
        fetchState()
    }

    @objc private func disableHelper() {
        do {
            try helperService.unregister()
            showAlert("helper disabled", "The knocker helper has been stopped and unregistered.")
        } catch {
            showAlert("couldn't unregister", error.localizedDescription)
        }
        fetchState()
    }

    @objc private func openLoginItems() {
        // Opens System Settings → Login Items & Extensions (macOS 13+).
        let url = URL(string: "x-apple.systempreferences:com.apple.LoginItems-Settings.extension")!
        NSWorkspace.shared.open(url)
    }

    private func statusName(_ s: SMAppService.Status) -> String {
        switch s {
        case .notRegistered:    return "not registered"
        case .enabled:          return "enabled"
        case .requiresApproval: return "requires approval"
        case .notFound:         return "not found"
        @unknown default:       return "unknown"
        }
    }

    private func showAlert(_ title: String,
                           _ info: String,
                           openSettings: Bool = false) {
        NSApp.activate(ignoringOtherApps: true)
        let a = NSAlert()
        a.messageText = title
        a.informativeText = info
        a.addButton(withTitle: "OK")
        if openSettings {
            a.addButton(withTitle: "Open System Settings")
        }
        let res = a.runModal()
        if openSettings && res == .alertSecondButtonReturn {
            openLoginItems()
        }
    }

    // MARK: - Polling

    private func startPolling() {
        pollTimer = Timer.scheduledTimer(withTimeInterval: 0.4, repeats: true) { [weak self] _ in
            self?.fetchState()
        }
        pollTimer?.tolerance = 0.1
        fetchState()
    }

    private func fetchState() {
        guard let url = URL(string: "\(kHelperURL)/state") else { return }
        var req = URLRequest(url: url)
        req.timeoutInterval = 0.8
        URLSession.shared.dataTask(with: req) { [weak self] data, _, err in
            guard let self = self else { return }
            if err != nil || data == nil {
                DispatchQueue.main.async { self.markOffline() }
                return
            }
            if let json = try? JSONSerialization.jsonObject(with: data!) as? [String: Any] {
                DispatchQueue.main.async { self.applyState(json) }
            } else {
                DispatchQueue.main.async { self.markOffline() }
            }
        }.resume()
    }

    private func markOffline() {
        daemonOnline = false
        statusItem.button?.title = iconOffline

        let s = helperService.status
        let text: String
        switch s {
        case .notRegistered:    text = "status: helper not installed"
        case .enabled:          text = "status: helper loading…"
        case .requiresApproval: text = "status: approval required"
        case .notFound:         text = "status: helper binary missing"
        @unknown default:       text = "status: unknown"
        }
        statusItem.menu?.item(withTag: tagStatus)?.title = text

        let enableItem  = statusItem.menu?.item(withTag: tagEnable)
        let disableItem = statusItem.menu?.item(withTag: tagDisable)
        enableItem?.isHidden  = (s == .enabled)
        disableItem?.isHidden = (s != .enabled)
    }

    private func applyState(_ json: [String: Any]) {
        daemonOnline = true
        let cfg = json["cfg"] as? [String: Any] ?? [:]
        let events = json["events"] as? [[String: Any]] ?? []

        let dryRun = cfg["dry_run"] as? Bool ?? true
        fireOn = !dryRun
        let sens = cfg["sensitivity"] as? Double ?? 0
        let lat  = cfg["lateral_threshold"] as? Double ?? 0

        statusItem.menu?.item(withTag: tagStatus)?.title = "status: running"
        statusItem.menu?.item(withTag: tagEnable)?.isHidden = true
        statusItem.menu?.item(withTag: tagDisable)?.isHidden = false

        if let last = events.last {
            let side = last["side"] as? String ?? "?"
            let amp  = last["amp"]  as? Double ?? 0
            statusItem.menu?.item(withTag: tagLastTap)?.title =
                String(format: "last tap: %@  (%.2fg)", side, amp)
            if events.count > lastEventCount {
                flash(side: side)
            }
        }
        lastEventCount = events.count

        statusItem.menu?.item(withTag: tagFire)?.title =
            fireOn ? "fire actions  ✓" : "fire actions  (off)"
        statusItem.menu?.item(withTag: tagSens)?.title =
            String(format: "sensitivity  (%.2fg)", sens)
        statusItem.menu?.item(withTag: tagLat)?.title =
            String(format: "lateral threshold  (%.2f)", lat)

        if statusItem.button?.title == iconOffline {
            statusItem.button?.title = iconIdle
        }
    }

    private func flash(side: String) {
        let icon: String
        switch side {
        case "left":   icon = iconLeft
        case "right":  icon = iconRight
        case "center": icon = iconCenter
        default:       icon = iconIdle
        }
        statusItem.button?.title = icon
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.18) { [weak self] in
            guard let self = self, self.daemonOnline else { return }
            self.statusItem.button?.title = self.iconIdle
        }
    }

    // MARK: - Actions

    @objc private func toggleFire() {
        patchConfig(["dry_run": fireOn])
    }

    @objc private func setSensitivity(_ sender: NSMenuItem) {
        if let v = sender.representedObject as? Double {
            patchConfig(["sensitivity": v])
        }
    }

    @objc private func setLateral(_ sender: NSMenuItem) {
        if let v = sender.representedObject as? Double {
            patchConfig(["lateral_threshold": v])
        }
    }

    @objc private func testFireLeft()  { testFire("left")  }
    @objc private func testFireRight() { testFire("right") }

    @objc private func openDashboard() {
        if let url = URL(string: "\(kHelperURL)/") {
            NSWorkspace.shared.open(url)
        }
    }

    // MARK: - HTTP helpers

    private func patchConfig(_ body: [String: Any]) {
        guard let url = URL(string: "\(kHelperURL)/config") else { return }
        var req = URLRequest(url: url)
        req.httpMethod = "POST"
        req.setValue("application/json", forHTTPHeaderField: "Content-Type")
        req.httpBody = try? JSONSerialization.data(withJSONObject: body)
        URLSession.shared.dataTask(with: req) { [weak self] _, _, _ in
            DispatchQueue.main.async { self?.fetchState() }
        }.resume()
    }

    private func testFire(_ side: String) {
        guard let url = URL(string: "\(kHelperURL)/test-fire?side=\(side)") else { return }
        URLSession.shared.dataTask(with: url).resume()
    }
}

// MARK: - main

let app = NSApplication.shared
let delegate = AppDelegate()
app.delegate = delegate
app.setActivationPolicy(.accessory)  // menu bar only, no Dock tile
app.run()
