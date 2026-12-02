// SPDX-License-Identifier: MIT
pragma solidity ^0.8.20;

contract MedBloc {
    /*//////////////////////////////////////////////////////////////
                                STRUCT
    //////////////////////////////////////////////////////////////*/
    struct Record {
        address patient;
        address doctor;
        string ipfsCid;
        uint256 createdAt;
    }

    /*//////////////////////////////////////////////////////////////
                                STORAGE
    //////////////////////////////////////////////////////////////*/
    mapping(address => bool) public isPatient;
    mapping(address => bool) public isDoctor;

    // patient => doctor => access
    mapping(address => mapping(address => bool)) public access;

    // recordId => Record
    mapping(uint256 => Record) private records;

    // patient => recordIds[]
    mapping(address => uint256[]) private patientRecords;

    uint256 private recordCount;

    /*//////////////////////////////////////////////////////////////
                                EVENTS
    //////////////////////////////////////////////////////////////*/
    event PatientRegistered(address indexed patient);
    event DoctorRegistered(address indexed doctor);

    event AccessGranted(address indexed patient, address indexed doctor);
    event AccessRevoked(address indexed patient, address indexed doctor);

    event RecordAdded(
        uint256 indexed recordId,
        address indexed patient,
        address indexed doctor,
        string ipfsCid
    );

    /*//////////////////////////////////////////////////////////////
                              CONSTRUCTOR
    //////////////////////////////////////////////////////////////*/
    constructor(
        address[] memory initialPatients,
        address[] memory initialDoctors
    ) {
        for (uint256 i = 0; i < initialPatients.length; i++) {
            isPatient[initialPatients[i]] = true;
            emit PatientRegistered(initialPatients[i]);
        }

        for (uint256 i = 0; i < initialDoctors.length; i++) {
            isDoctor[initialDoctors[i]] = true;
            emit DoctorRegistered(initialDoctors[i]);
        }
    }

    /*//////////////////////////////////////////////////////////////
                              MODIFIERS
    //////////////////////////////////////////////////////////////*/
    modifier onlyPatient() {
        require(isPatient[msg.sender], "Only patient");
        _;
    }

    modifier onlyDoctor() {
        require(isDoctor[msg.sender], "Only doctor");
        _;
    }

    /*//////////////////////////////////////////////////////////////
                         REGISTRATION (OPTIONAL)
    //////////////////////////////////////////////////////////////*/
    function registerPatient() external {
        require(!isPatient[msg.sender], "Already patient");
        isPatient[msg.sender] = true;
        emit PatientRegistered(msg.sender);
    }

    function registerDoctor() external {
        require(!isDoctor[msg.sender], "Already doctor");
        isDoctor[msg.sender] = true;
        emit DoctorRegistered(msg.sender);
    }

    /*//////////////////////////////////////////////////////////////
                            ACCESS CONTROL
    //////////////////////////////////////////////////////////////*/
    function grantAccess(address doctor) external onlyPatient {
        require(isDoctor[doctor], "Not doctor");
        access[msg.sender][doctor] = true;
        emit AccessGranted(msg.sender, doctor);
    }

    function revokeAccess(address doctor) external onlyPatient {
        access[msg.sender][doctor] = false;
        emit AccessRevoked(msg.sender, doctor);
    }

    /*//////////////////////////////////////////////////////////////
                        MEDICAL RECORD (IPFS)
    //////////////////////////////////////////////////////////////*/
    function addRecord(
        address patient,
        string calldata ipfsCid
    ) external onlyDoctor {
        require(isPatient[patient], "Patient not registered");
        require(access[patient][msg.sender], "No access from patient");
        require(bytes(ipfsCid).length > 0, "Empty CID");

        recordCount++;

        records[recordCount] = Record({
            patient: patient,
            doctor: msg.sender,
            ipfsCid: ipfsCid,
            createdAt: block.timestamp
        });

        patientRecords[patient].push(recordCount);

        emit RecordAdded(recordCount, patient, msg.sender, ipfsCid);
    }

    /*//////////////////////////////////////////////////////////////
                            READ FUNCTIONS
    //////////////////////////////////////////////////////////////*/
    function getRecord(
        uint256 recordId
    ) external view returns (Record memory) {
        Record memory record = records[recordId];

        require(
            record.patient == msg.sender ||
            record.doctor == msg.sender,
            "Not authorized"
        );

        return record;
    }

    function getRecordCount() external view returns (uint256) {
        return recordCount;
    }

    function getRecordIdsOf(
        address patient
    ) external view returns (uint256[] memory) {
        require(
            msg.sender == patient || isDoctor[msg.sender],
            "Not authorized"
        );
        return patientRecords[patient];
    }

    function getMyRecordIds() external view returns (uint256[] memory) {
        return patientRecords[msg.sender];
    }
}
