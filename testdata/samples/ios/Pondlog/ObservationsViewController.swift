import UIKit

final class ObservationsViewController: UIViewController, UITableViewDataSource {
    @IBOutlet private var headline: UILabel!
    @IBOutlet private var table: UITableView!

    private let api = PondApi(base: URL(string: "https://pondlog.example.com/")!)
    private let network = NetworkStatus()
    private var observations: [Observation] = []
    private var loading = false

    override func viewDidLoad() {
        super.viewDidLoad()
        headline.text = "Pondlog: what people saw at the ponds, with the temperature of the water"
        network.start { [weak self] in self?.load() }
        load()
    }

    private func load() {
        guard !loading, observations.isEmpty else { return }
        loading = true
        MBProgressHUD.showAdded(to: view, animated: true)
        Task {
            do {
                observations = try await api.observations()
                AppLog.info("Loaded \(observations.count) observations")
                table.reloadData()
            } catch {
                AppLog.warning("Loading failed: \(error)")
                FailureNotice.showText("Could not load the observations", in: view)
            }
            MBProgressHUD.hide(for: view, animated: true)
            loading = false
        }
    }

    func tableView(_ tableView: UITableView, numberOfRowsInSection section: Int) -> Int {
        observations.count
    }

    func tableView(_ tableView: UITableView, cellForRowAt indexPath: IndexPath) -> UITableViewCell {
        let cell = tableView.dequeueReusableCell(withIdentifier: "observation", for: indexPath)
        let item = observations[indexPath.row]
        let light = Daylight.label(at: item.takenAt, latitude: item.latitude, longitude: item.longitude)
        cell.textLabel?.text = "\(item.takenAt.formatted()) (\(light)): \(item.waterCelsius) °C"
        cell.detailTextLabel?.text = try? NoteText.plain(item.noteHtml)
        return cell
    }
}
