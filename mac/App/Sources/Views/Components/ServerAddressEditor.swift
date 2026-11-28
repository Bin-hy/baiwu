import SwiftUI

struct ServerAddressEditor: View {
    @Binding var value: String
    let onSave: (String) -> String?

    @State private var error = ""
    @State private var saved = false

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack(spacing: 8) {
                TextField("https://binerp.example.com", text: $value)
                    .textFieldStyle(.roundedBorder)
                    .font(.system(.body, design: .monospaced))
                    .accessibilityLabel("控制面服务地址")
                Button("保存") {
                    if let issue = onSave(value) {
                        error = issue
                        saved = false
                    } else {
                        error = ""
                        saved = true
                    }
                }
                .disabled(value.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
            }
            if !error.isEmpty {
                Text(error)
                    .font(.caption)
                    .foregroundStyle(.red)
            } else if saved {
                Label("已保存", systemImage: "checkmark.circle")
                    .font(.caption)
                    .foregroundStyle(.green)
            }
        }
        .onChange(of: value) { _ in
            error = ""
            saved = false
        }
    }
}
