import AppKit
import SwiftUI

struct MainShellView: View {
    @EnvironmentObject private var model: AppModel
    @State private var selection: AppSection? = .home

    var body: some View {
        NavigationSplitView {
            VStack(spacing: 0) {
                brand
                Divider()
                List(selection: $selection) {
                    Section("工作台") {
                        ForEach(AppSection.allCases) { section in
                            Label(section.title, systemImage: section.systemImage)
                                .tag(section)
                        }
                    }
                }
                .listStyle(.sidebar)
                Divider()
                accountFooter
            }
            .navigationSplitViewColumnWidth(min: 210, ideal: 230, max: 280)
        } detail: {
            detail
                .toolbar {
                    ToolbarItem(placement: .primaryAction) {
                        HStack(spacing: 10) {
                            ConnectionStatusBadge(state: model.connectionState)
                            Button {
                                Task { await model.refreshNow() }
                            } label: {
                                Image(systemName: "arrow.clockwise")
                            }
                            .help("刷新状态")
                            .disabled(model.busy)
                        }
                    }
                }
        }
        .navigationSplitViewStyle(.balanced)
        .onAppear {
            applyRequestedSection()
        }
        .onChange(of: model.requestedSection) { _ in
            applyRequestedSection()
        }
    }

    private var brand: some View {
        HStack(spacing: 10) {
            Image(systemName: "shield.lefthalf.filled")
                .font(.system(size: 18, weight: .semibold))
                .foregroundStyle(.white)
                .frame(width: 34, height: 34)
                .background(Color.accentColor, in: RoundedRectangle(cornerRadius: 9))
            VStack(alignment: .leading, spacing: 1) {
                Text("BinERP")
                    .font(.headline)
                Text("企业网络工作台")
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }
            Spacer(minLength: 0)
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 12)
    }

    private var accountFooter: some View {
        HStack(spacing: 9) {
            Image(systemName: "person.crop.circle.fill")
                .font(.title3)
                .foregroundStyle(.secondary)
            VStack(alignment: .leading, spacing: 1) {
                Text(model.userName.isEmpty ? "已登录" : model.userName)
                    .font(.callout.weight(.medium))
                    .lineLimit(1)
                Text(model.connectionState.title)
                    .font(.caption2)
                    .foregroundStyle(.secondary)
            }
            Spacer(minLength: 0)
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 10)
    }

    @ViewBuilder
    private var detail: some View {
        switch selection ?? .home {
        case .home:
            HomeView {
                selection = .settings
            }
        case .device:
            DeviceView()
        case .account:
            AccountView()
        case .settings:
            SettingsView()
        }
    }

    private func applyRequestedSection() {
        if let requested = model.requestedSection {
            selection = requested
            model.requestedSection = nil
        } else if selection == nil {
            selection = .home
        }
    }
}
