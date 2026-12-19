import AVKit
import UIKit

@main
final class App: UIResponder, UIApplicationDelegate {
    func application(_ application: UIApplication, configurationForConnecting session: UISceneSession,
                     options: UIScene.ConnectionOptions) -> UISceneConfiguration {
        let config = UISceneConfiguration(name: nil, sessionRole: session.role)
        config.delegateClass = Scene.self
        return config
    }
}

final class Scene: UIResponder, UIWindowSceneDelegate {
    var window: UIWindow?

    func scene(_ scene: UIScene, willConnectTo session: UISceneSession, options: UIScene.ConnectionOptions) {
        guard let scene = scene as? UIWindowScene else { return }
        let window = UIWindow(windowScene: scene)
        window.rootViewController = Sources()
        window.makeKeyAndVisible()
        self.window = window
    }
}

final class Sources: UIViewController {
    private var timer: Timer?

    override func viewDidLoad() {
        super.viewDidLoad()
        view.backgroundColor = .black
        let stack = UIStackView()
        stack.axis = .vertical
        stack.alignment = .center
        stack.spacing = 42
        stack.translatesAutoresizingMaskIntoConstraints = false
        view.addSubview(stack)
        NSLayoutConstraint.activate([
            stack.centerXAnchor.constraint(equalTo: view.centerXAnchor),
            stack.centerYAnchor.constraint(equalTo: view.centerYAnchor)
        ])
        let title = UILabel()
        title.text = "AVPlayer"
        title.font = .preferredFont(forTextStyle: .title1)
        title.textColor = .white
        stack.addArrangedSubview(title)
        for (label, key) in [("Static file", "STATIC_CLIP"), ("Kivo file", "SERVER_CLIP")] {
            guard let value = ProcessInfo.processInfo.environment[key],
                  let url = URL(string: value), url.host != nil else { continue }
            let button = UIButton(type: .system, primaryAction: UIAction(title: label) { [weak self] _ in
                self?.play(url, source: key)
            })
            stack.addArrangedSubview(button)
        }
        if stack.arrangedSubviews.count == 1 {
            title.text = "Run from Xcode with a test URL."
        }
    }

    override func viewDidAppear(_ animated: Bool) {
        super.viewDidAppear(animated)
        timer?.invalidate()
        timer = nil
    }

    private func play(_ url: URL, source: String) {
        let controller = AVPlayerViewController()
        let player = AVPlayer(url: url)
        controller.player = player
        present(controller, animated: true) {
            player.play()
        }

        // Read-only sampling. Never print URLs, port names, or error descriptions.
        guard !CommandLine.arguments.contains("-noSamples") else { return }
        let start = ProcessInfo.processInfo.systemUptime
        let session = AVAudioSession.sharedInstance()
        print("LAB begin source=\(source) os=\(UIDevice.current.systemVersion)")
        timer = Timer.scheduledTimer(withTimeInterval: 1, repeats: true) { [weak player] timer in
            guard let player, let item = player.currentItem else {
                timer.invalidate()
                return
            }
            let route = session.currentRoute.outputs.map { $0.portType.rawValue }
            let ranges = item.loadedTimeRanges.map { $0.timeRangeValue.end.seconds }
            let elapsed = ProcessInfo.processInfo.systemUptime - start
            let error = (item.error as NSError?)?.code ?? (player.error as NSError?)?.code ?? 0
            print("LAB \(source) t=\(elapsed) pos=\(player.currentTime().seconds) rate=\(player.rate) route=\(route) channels=\(session.outputNumberOfChannels) max=\(session.maximumOutputNumberOfChannels) ends=\(ranges) bytes=\(item.accessLog()?.events.last?.numberOfBytesTransferred ?? -1) error=\(error)")
        }
    }
}
