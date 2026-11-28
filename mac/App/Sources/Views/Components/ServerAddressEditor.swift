import SwiftUI

struct ServerAddressEditor: View {
    @Binding var value: String
    let requiresConfirmation: ((String) -> Bool)?
    let onSave: (String) -> String?

    @State private var error = ""
    @State private var saved = false
    @State private var confirming = false
    @State private var pendingValue: String?

    init(
        value: Binding<String>,
        requiresConfirmation: ((String) -> Bool)? = nil,
        onSave: @escaping (String) -> String?
    ) {
        _value = value
        self.requiresConfirmation = requiresConfirmation
        self.onSave = onSave
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack(spacing: 8) {
                TextField("https://binerp.example.com", text: $value)
                    .textFieldStyle(.roundedBorder)
                    .font(.system(.body, design: .monospaced))
                    .accessibilityLabel("控制面服务地址")
                Button("保存") {
                    if requiresConfirmation?(value) == true {
                        pendingValue = value
                        confirming = true
                    } else {
                        save(value)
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
        .alert("切换后端？", isPresented: $confirming) {
            Button("切换", role: .destructive) {
                if let pendingValue {
                    save(pendingValue)
                }
            }
            Button("取消", role: .cancel) {
                pendingValue = nil
            }
        } message: {
            Text("切换后端会退出当前登录并停止隧道，需要重新登录。Helper 首次连接新后端时会要求确认其 profile 公钥。")
        }
    }

    private func save(_ candidate: String) {
        if let issue = onSave(candidate) {
            error = issue
            saved = false
        } else {
            error = ""
            saved = true
        }
        pendingValue = nil
    }
}
