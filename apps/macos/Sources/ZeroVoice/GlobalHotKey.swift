import Carbon.HIToolbox
import Foundation

public enum HotKeyError: LocalizedError {
    case registration(OSStatus)
    public var errorDescription: String? { "⌥Space is already in use (status \(status)). The in-app microphone remains available." }
    private var status: OSStatus { if case .registration(let value) = self { value } else { 0 } }
}

public final class GlobalPushToTalkHotKey: @unchecked Sendable {
    private final class State: @unchecked Sendable {
        let lock = NSLock()
        var callback: (@Sendable (Bool) -> Void)?
        var installedHandler: EventHandlerRef?
    }
    private static let signature: OSType = 0x5A45524F // ZERO
    private static let identifier: UInt32 = 1
    private static let state = State()

    private var reference: EventHotKeyRef?

    public init(onPressedChanged: @escaping @Sendable (Bool) -> Void) throws {
        Self.state.lock.lock()
        Self.state.callback = onPressedChanged
        if Self.state.installedHandler == nil {
            var events = [
                EventTypeSpec(eventClass: OSType(kEventClassKeyboard), eventKind: UInt32(kEventHotKeyPressed)),
                EventTypeSpec(eventClass: OSType(kEventClassKeyboard), eventKind: UInt32(kEventHotKeyReleased))
            ]
            let status = InstallEventHandler(GetApplicationEventTarget(), { _, event, _ in
                guard let event else { return OSStatus(eventNotHandledErr) }
                var hotKeyID = EventHotKeyID()
                let read = GetEventParameter(event, EventParamName(kEventParamDirectObject), EventParamType(typeEventHotKeyID), nil, MemoryLayout<EventHotKeyID>.size, nil, &hotKeyID)
                guard read == noErr, hotKeyID.signature == GlobalPushToTalkHotKey.signature, hotKeyID.id == GlobalPushToTalkHotKey.identifier else { return OSStatus(eventNotHandledErr) }
                let pressed = GetEventKind(event) == UInt32(kEventHotKeyPressed)
                GlobalPushToTalkHotKey.state.lock.lock()
                let handler = GlobalPushToTalkHotKey.state.callback
                GlobalPushToTalkHotKey.state.lock.unlock()
                handler?(pressed)
                return noErr
            }, events.count, &events, nil, &Self.state.installedHandler)
            if status != noErr {
                Self.state.lock.unlock()
                throw HotKeyError.registration(status)
            }
        }
        Self.state.lock.unlock()

        let hotKeyID = EventHotKeyID(signature: Self.signature, id: Self.identifier)
        let status = RegisterEventHotKey(UInt32(kVK_Space), UInt32(optionKey), hotKeyID, GetApplicationEventTarget(), 0, &reference)
        if status != noErr { throw HotKeyError.registration(status) }
    }

    deinit {
        if let reference { UnregisterEventHotKey(reference) }
        Self.state.lock.lock()
        Self.state.callback = nil
        Self.state.lock.unlock()
    }
}
