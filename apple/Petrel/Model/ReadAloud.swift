import AVFoundation
import NaturalLanguage
import Observation

/// Read aloud, as Outlook has it: one message at a time, in its own
/// language where the device can tell it.
@MainActor @Observable
final class ReadAloud: NSObject, AVSpeechSynthesizerDelegate {
    static let shared = ReadAloud()

    /// The message being read, if any.
    private(set) var id: String?
    private(set) var paused = false
    @ObservationIgnored private let synth = AVSpeechSynthesizer()

    override init() {
        super.init()
        synth.delegate = self
    }

    /// The text worth reading: sender, subject, the message without quoted history or signature.
    static func text(sender: String, subject: String, html: String) -> String {
        let unquoted = html.replacingOccurrences(of: #"(?is)<blockquote\b.*?</blockquote>"#, with: "", options: .regularExpression)
        var body = ComposeView.text(of: unquoted)
        if let sig = body.range(of: "\n-- \n") ?? body.range(of: "\n--\n") { body = String(body[..<sig.lowerBound]) }
        let head = [sender, subject].filter { !$0.isEmpty }.map { $0.last.map { ".!?…".contains($0) } == true ? $0 : $0 + "." }
        return (head + [body]).joined(separator: "\n")
    }

    func speak(_ id: String, _ text: String) {
        stop()
        self.id = id
        let r = NLLanguageRecognizer()
        r.processString(String(text.prefix(2000)))
        let u = AVSpeechUtterance(string: text)
        if let lang = r.dominantLanguage?.rawValue, let voice = AVSpeechSynthesisVoice(language: lang) { u.voice = voice }
        #if os(iOS)
        try? AVAudioSession.sharedInstance().setCategory(.playback, mode: .spokenAudio, options: [.duckOthers])
        try? AVAudioSession.sharedInstance().setActive(true)
        #endif
        synth.speak(u)
    }

    func togglePause() {
        if paused { synth.continueSpeaking() } else { synth.pauseSpeaking(at: .word) }
        paused.toggle()
    }

    func stop() {
        if synth.isSpeaking || synth.isPaused { synth.stopSpeaking(at: .immediate) }
        finished()
    }

    private func finished() {
        id = nil
        paused = false
        #if os(iOS)
        try? AVAudioSession.sharedInstance().setActive(false, options: .notifyOthersOnDeactivation)
        #endif
    }

    nonisolated func speechSynthesizer(_ synthesizer: AVSpeechSynthesizer, didFinish utterance: AVSpeechUtterance) {
        Task { @MainActor in self.finished() }
    }
}
