import KivoCore
import SwiftUI
import UIKit

extension ThisDevice {
    private static var pad: Bool { UIDevice.current.userInterfaceIdiom == .pad }

    /// Under "Sign out everywhere else?".
    static var staysSignedIn: String {
        pad
            ? String(localized: "Signs out all other browsers and apps. This iPad stays signed in.")
            : String(localized: "Signs out all other browsers and apps. This iPhone stays signed in.")
    }
}

extension View {
    func signOutConfirmation(isPresented: Binding<Bool>, signedOut: @escaping () -> Void = {}) -> some View {
        modifier(SignOutConfirmation(isPresented: isPresented, signedOut: signedOut))
    }
}

private struct SignOutConfirmation: ViewModifier {
    @Binding var isPresented: Bool
    let signedOut: () -> Void
    @Environment(ServerModel.self) private var server

    func body(content: Content) -> some View {
        content.confirmationDialog(ThisDevice.signOutQuestion, isPresented: $isPresented, titleVisibility: .visible) {
            Button(String(localized: "Sign out"), role: .destructive) {
                signedOut()
                Task { await server.signOut() }
            }
        } message: {
            if !server.downloads.isEmpty {
                Text("Downloads stay on this device. Sign back in with this account to use them.")
            }
        }
    }
}
