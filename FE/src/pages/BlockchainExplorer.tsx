import { useState, useMemo, useEffect } from 'react';
import { getServices } from '../services/api';
import { Search, ExternalLink, CheckCircle, XCircle, Loader2 } from 'lucide-react';
import { getMedblocContract } from '../services/medbloc';
import { getSigner } from '../services/web3';
import { getErrorMessage } from '../utils/error';

interface BackendServicesStatus {
  eth_connected?: boolean;
  firebase_present?: boolean;
  in_memory_records?: number;
}

interface BlockchainRecord {
  id: string;
  recordId: string;
  timestamp: number;
  patientAddress: string;
  doctorAddress: string;
  ipfsCid: string;
  status: 'confirmed';
}

export default function BlockchainExplorer() {
  const [searchTerm, setSearchTerm] = useState('');
  const [expandedRow, setExpandedRow] = useState<string | null>(null);
  const [services, setServices] = useState<BackendServicesStatus | null>(null);
  const [records, setRecords] = useState<BlockchainRecord[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    (async () => {
      try {
        const res = await getServices();
        setServices(res);
      } catch (err) {
        console.error('Failed to fetch services', err);
      }
    })();
  }, []);

  useEffect(() => {
    fetchMyRecords();
  }, []);

  const fetchMyRecords = async () => {
    setLoading(true);
    setError(null);
    try {
      const signer = await getSigner();
      const patientAddress = await signer.getAddress();
      const contract = await getMedblocContract();
      
      // Check if user is registered as patient
      const isPatient = await contract.isPatient(patientAddress);
      if (!isPatient) {
        setError('You are not registered as a patient. Please register first.');
        setRecords([]);
        setLoading(false);
        return;
      }

      // Get record IDs for this patient
      const recordIds = await contract.getMyRecordIds();
      
      if (recordIds.length === 0) {
        setRecords([]);
        setLoading(false);
        return;
      }

      // Fetch all records
      const recordPromises = (recordIds as bigint[]).map(async (id: bigint) => {
        const record = await contract.getRecord(id);
        return {
          id: id.toString(),
          recordId: id.toString(),
          patientAddress: record.patient,
          doctorAddress: record.doctor,
          ipfsCid: record.ipfsCid,
          timestamp: Number(record.createdAt) * 1000, // Convert to milliseconds
          status: 'confirmed' as const,
        };
      });

      const fetchedRecords = await Promise.all(recordPromises);
      setRecords(fetchedRecords);
    } catch (err: unknown) {
      console.error('Failed to fetch records', err);
      setError(
        getErrorMessage(
          err,
          'Failed to fetch records. Please make sure you are connected and registered as a patient.'
        )
      );
      setRecords([]);
    } finally {
      setLoading(false);
    }
  };

  const filteredRecords = useMemo(() => {
    return records.filter((record) => {
      const matchesSearch =
        record.patientAddress.toLowerCase().includes(searchTerm.toLowerCase()) ||
        record.doctorAddress.toLowerCase().includes(searchTerm.toLowerCase()) ||
        record.ipfsCid.toLowerCase().includes(searchTerm.toLowerCase()) ||
        record.recordId.toLowerCase().includes(searchTerm.toLowerCase());

      return matchesSearch;
    });
  }, [records, searchTerm]);

  const formatAddress = (address: string) => `${address.slice(0, 6)}...${address.slice(-4)}`;
  const formatHash = (hash: string) => `${hash.slice(0, 12)}...${hash.slice(-8)}`;

  const formatTime = (timestamp: number) => {
    const now = Date.now();
    const diff = now - timestamp;
    const hours = Math.floor(diff / 3600000);
    const days = Math.floor(hours / 24);

    if (days > 0) return `${days}d ago`;
    if (hours > 0) return `${hours}h ago`;
    return 'Just now';
  };

  return (
    <div className="min-h-screen pt-20 pb-20 px-4 sm:px-6 lg:px-8">
      <div className="max-w-7xl mx-auto">
        <div className="mb-8">
          <h1 className="text-4xl font-bold text-white mb-2">My Records</h1>
          <p className="text-gray-400">View your medical records stored on the blockchain</p>
        </div>

        {error && (
          <div className="mb-6 p-4 rounded-lg bg-red-500/10 border border-red-500/30 flex items-start gap-3">
            <XCircle className="w-5 h-5 text-red-400 mt-0.5" />
            <div>
              <p className="text-sm font-semibold text-red-300">{error}</p>
            </div>
          </div>
        )}

        <div className="grid md:grid-cols-3 gap-4 mb-8">
          <div className="md:col-span-3">
            <div className="relative">
              <Search className="absolute left-4 top-1/2 transform -translate-y-1/2 w-5 h-5 text-gray-500" />
              <input
                type="text"
                placeholder="Search by address, IPFS CID, or record ID..."
                value={searchTerm}
                onChange={(e) => setSearchTerm(e.target.value)}
                className="w-full pl-12 pr-4 py-3 bg-slate-700/50 border border-slate-600 rounded-lg text-white placeholder-gray-400 focus:outline-none focus:border-blue-500 transition-colors"
              />
            </div>
          </div>
        </div>

        {loading && (
          <div className="flex items-center justify-center py-12">
            <Loader2 className="w-8 h-8 text-blue-400 animate-spin" />
            <span className="ml-3 text-gray-400">Loading records...</span>
          </div>
        )}

        {!loading && (
          <div className="bg-gradient-to-br from-slate-700/50 to-slate-800/50 border border-slate-600/50 rounded-xl overflow-hidden">
            <div className="overflow-x-auto">
              <table className="w-full">
                <thead>
                  <tr className="border-b border-slate-600 bg-slate-800/50">
                    <th className="px-6 py-4 text-left text-sm font-semibold text-gray-300">Record ID</th>
                    <th className="px-6 py-4 text-left text-sm font-semibold text-gray-300">Patient</th>
                    <th className="px-6 py-4 text-left text-sm font-semibold text-gray-300">Doctor</th>
                    <th className="px-6 py-4 text-left text-sm font-semibold text-gray-300">IPFS CID</th>
                    <th className="px-6 py-4 text-left text-sm font-semibold text-gray-300">Status</th>
                    <th className="px-6 py-4 text-left text-sm font-semibold text-gray-300">Time</th>
                    <th className="px-6 py-4 text-left text-sm font-semibold text-gray-300">Action</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-700">
                  {filteredRecords.map((record) => (
                    <tr
                      key={record.id}
                      className="hover:bg-slate-700/30 transition-colors duration-200 border-b border-slate-700/50"
                    >
                      <td className="px-6 py-4 text-sm">
                        <code className="text-blue-400 font-mono">{record.recordId}</code>
                      </td>
                      <td className="px-6 py-4 text-sm">
                        <code className="text-cyan-400 font-mono">{formatAddress(record.patientAddress)}</code>
                      </td>
                      <td className="px-6 py-4 text-sm">
                        <code className="text-purple-400 font-mono">{formatAddress(record.doctorAddress)}</code>
                      </td>
                      <td className="px-6 py-4 text-sm">
                        <code className="text-green-400 font-mono text-xs">{formatHash(record.ipfsCid)}</code>
                      </td>
                      <td className="px-6 py-4 text-sm">
                        <div className="flex items-center gap-2">
                          {record.status === 'confirmed' && (
                            <>
                              <CheckCircle className="w-4 h-4 text-green-400" />
                              <span className="text-green-400">Confirmed</span>
                            </>
                          )}
                        </div>
                      </td>
                      <td className="px-6 py-4 text-sm text-gray-400">{formatTime(record.timestamp)}</td>
                      <td className="px-6 py-4 text-sm">
                        <button
                          onClick={() => setExpandedRow(expandedRow === record.id ? null : record.id)}
                          className="text-blue-400 hover:text-blue-300 flex items-center gap-1 transition-colors"
                        >
                          Details
                          <ExternalLink className="w-4 h-4" />
                        </button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>

            {filteredRecords.length === 0 && !error && (
              <div className="p-8 text-center">
                <p className="text-gray-400">No records found. Your medical records will appear here once they are created.</p>
              </div>
            )}
          </div>
        )}

        {expandedRow && (
          <div className="mt-8 animate-in fade-in slide-in-from-bottom-4 duration-300">
            {filteredRecords
              .filter((r) => r.id === expandedRow)
              .map((record) => (
                <div key={record.id} className="bg-gradient-to-br from-slate-700/50 to-slate-800/50 border border-slate-600/50 rounded-xl p-8">
                  <h3 className="text-xl font-bold text-white mb-6">Record Details</h3>

                  <div className="grid md:grid-cols-2 gap-6">
                    <div>
                      <p className="text-sm text-gray-400 mb-1">Record ID</p>
                      <code className="text-blue-400 font-mono break-all text-sm">{record.recordId}</code>
                    </div>

                    <div>
                      <p className="text-sm text-gray-400 mb-1">IPFS CID</p>
                      <code className="text-cyan-400 font-mono break-all text-sm">{record.ipfsCid}</code>
                    </div>

                    <div>
                      <p className="text-sm text-gray-400 mb-1">Patient Address</p>
                      <code className="text-cyan-400 font-mono text-sm break-all">{record.patientAddress}</code>
                    </div>

                    <div>
                      <p className="text-sm text-gray-400 mb-1">Doctor Address</p>
                      <code className="text-purple-400 font-mono text-sm break-all">{record.doctorAddress}</code>
                    </div>

                    <div>
                      <p className="text-sm text-gray-400 mb-1">Created At</p>
                      <p className="text-white">{new Date(record.timestamp).toLocaleString()}</p>
                    </div>

                    <div className="md:col-span-2">
                      <p className="text-sm text-gray-400 mb-2">Verification</p>
                      <div className="bg-slate-800/50 rounded-lg p-4 border border-slate-600">
                        <p className="text-sm text-green-300 flex items-center gap-2 mb-2">
                          <CheckCircle className="w-4 h-4" />
                          Record verified on blockchain
                        </p>
                        <p className="text-xs text-gray-400">
                          This medical record has been cryptographically verified and is immutable.
                        </p>
                      </div>
                    </div>
                  </div>

                  <button
                    onClick={() => setExpandedRow(null)}
                    className="mt-6 px-4 py-2 bg-slate-700 hover:bg-slate-600 text-white rounded-lg transition-colors text-sm font-medium"
                  >
                    Close
                  </button>
                </div>
              ))}
          </div>
        )}

        <div className="mt-8 p-6 rounded-xl bg-blue-500/10 border border-blue-500/20">
          <h3 className="text-lg font-semibold text-white mb-3">Backend Services</h3>
          <div className="grid md:grid-cols-3 gap-4 text-sm">
            <div>
              <p className="text-gray-400 mb-1">Ethereum Connected</p>
              <p className="text-blue-300 font-semibold">{services ? (services.eth_connected ? 'Yes' : 'No') : 'Loading...'}</p>
            </div>
            <div>
              <p className="text-gray-400 mb-1">Firestore Config</p>
              <p className="text-blue-300 font-semibold">{services ? (services.firebase_present ? 'Configured' : 'Not present') : 'Loading...'}</p>
            </div>
            <div>
              <p className="text-gray-400 mb-1">In-Memory Records</p>
              <p className="text-blue-300 font-semibold">{services ? services.in_memory_records : 'Loading...'}</p>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}

 
