import Testing
import Foundation
@testable import LazyToolCore

@Suite("DeviceViewModel Tests")
struct DeviceViewModelTests {
    @Test("updateDevice adds new device")
    func updateDeviceAddsNew() {
        let vm = DeviceViewModel(apiClient: APIClient(baseURL: "http://localhost:9999"))
        let device = Device(id: "d1", name: "Test", platform: "macos", isOnline: true)
        vm.updateDevice(device)
        #expect(vm.devices.count == 1)
        #expect(vm.devices[0].name == "Test")
    }

    @Test("updateDevice replaces existing device")
    func updateDeviceReplacesExisting() {
        let vm = DeviceViewModel(apiClient: APIClient(baseURL: "http://localhost:9999"))
        vm.updateDevice(Device(id: "d1", name: "Old", platform: "macos", isOnline: true))
        vm.updateDevice(Device(id: "d1", name: "New", platform: "macos", isOnline: false))
        #expect(vm.devices.count == 1)
        #expect(vm.devices[0].name == "New")
    }

    @Test("onlineCount filters correctly")
    func onlineCount() {
        let vm = DeviceViewModel(apiClient: APIClient(baseURL: "http://localhost:9999"))
        vm.updateDevice(Device(id: "d1", name: "A", platform: "macos", isOnline: true))
        vm.updateDevice(Device(id: "d2", name: "B", platform: "ios", isOnline: false))
        #expect(vm.onlineCount == 1)
    }
}

@Suite("TaskViewModel Tests")
struct TaskViewModelTests {
    @Test("filterByStatus returns matching tasks")
    func filterByStatus() {
        let vm = TaskViewModel(apiClient: APIClient(baseURL: "http://localhost:9999"))
        vm.tasks = [
            TaskRecord(id: "t1", name: "A", source: .rule, status: .success),
            TaskRecord(id: "t2", name: "B", source: .manual, status: .failed),
        ]
        vm.filterStatus = .failed
        #expect(vm.filteredTasks.count == 1)
        #expect(vm.filteredTasks[0].id == "t2")
    }

    @Test("addTask inserts at front")
    func addTaskInsertsAtFront() {
        let vm = TaskViewModel(apiClient: APIClient(baseURL: "http://localhost:9999"))
        vm.tasks = [TaskRecord(id: "t1", name: "Old", source: .rule, status: .success)]
        let newTask = TaskRecord(id: "t2", name: "New", source: .discussion, status: .running)
        vm.addTask(newTask)
        #expect(vm.tasks[0].id == "t2")
    }

    @Test("addTask updates existing task")
    func addTaskUpdatesExisting() {
        let vm = TaskViewModel(apiClient: APIClient(baseURL: "http://localhost:9999"))
        vm.tasks = [TaskRecord(id: "t1", name: "Old", source: .rule, status: .running)]
        vm.addTask(TaskRecord(id: "t1", name: "Old", source: .rule, status: .success))
        #expect(vm.tasks.count == 1)
        #expect(vm.tasks[0].status == .success)
    }
}

@Suite("RuleViewModel Tests")
struct RuleViewModelTests {
    @Test("startNewRule creates welcome message")
    func startNewRuleCreatesWelcomeMessage() {
        let vm = RuleViewModel(apiClient: APIClient(baseURL: "http://localhost:9999"))
        vm.startNewRule()
        #expect(vm.isCreatingNew == true)
        #expect(vm.chatMessages.count == 1)
        #expect(vm.chatMessages[0].role == .assistant)
    }

    @Test("confirmRule adds to list")
    func confirmRuleAddsToList() {
        let vm = RuleViewModel(apiClient: APIClient(baseURL: "http://localhost:9999"))
        vm.startNewRule()
        let rule = Rule(id: "r1", name: "Test Rule", isEnabled: true, triggerSummary: "test", actionSummary: "action", lastTriggered: nil, createdAt: Date())
        vm.confirmRule(rule)
        #expect(vm.rules.count == 1)
        #expect(vm.isCreatingNew == false)
        #expect(vm.selectedRuleID == "r1")
    }
}
