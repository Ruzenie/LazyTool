import Foundation

@Observable
public final class TaskViewModel {
    public var tasks: [TaskRecord] = []
    public var selectedTaskID: String?
    public var filterStatus: TaskRecord.TaskStatus?
    public var filterSource: TaskRecord.TaskSource?
    public var isLoading: Bool = false
    public var errorMessage: String?
    private let apiClient: APIClient

    public init(apiClient: APIClient) {
        self.apiClient = apiClient
    }

    public var selectedTask: TaskRecord? {
        tasks.first { $0.id == selectedTaskID }
    }

    public var filteredTasks: [TaskRecord] {
        tasks.filter { task in
            if let status = filterStatus, task.status != status { return false }
            if let source = filterSource, task.source != source { return false }
            return true
        }
    }

    public func loadTasks() async {
        isLoading = true
        errorMessage = nil
        defer { isLoading = false }
        do {
            tasks = try await apiClient.fetchTasks()
        } catch {
            errorMessage = "加载任务失败：\(error.localizedDescription)"
        }
    }

    public func addTask(_ task: TaskRecord) {
        if let idx = tasks.firstIndex(where: { $0.id == task.id }) {
            tasks[idx] = task
        } else {
            tasks.insert(task, at: 0)
        }
    }

    @MainActor
    public func deleteTask(id: String) async {
        errorMessage = nil
        do {
            try await apiClient.deleteTask(id: id)
            tasks.removeAll { $0.id == id }
            if selectedTaskID == id {
                selectedTaskID = nil
            }
        } catch {
            errorMessage = "删除任务失败：\(error.localizedDescription)"
        }
    }

    public func dismissError() {
        errorMessage = nil
    }
}
