// A small vehicle: parts, ports, attributes with units, and a connection.
package VehicleExample {
    private import ScalarValues::*;
    private import ISQ::*;
    private import SI::*;

    port def FuelPort {
        out attribute flowRate : VolumeFlowRateValue;
    }

    part def Engine {
        attribute power : PowerValue;
        port fuelIn : ~FuelPort;
    }

    part def FuelTank {
        attribute capacity : VolumeValue;
        port fuelOut : FuelPort;
    }

    part def Wheel {
        attribute diameter : LengthValue;
    }

    part def Vehicle {
        attribute mass : MassValue;
        part engine : Engine;
        part tank : FuelTank;
        part wheels : Wheel[4];

        connect tank.fuelOut to engine.fuelIn;
    }

    part car : Vehicle {
        attribute :>> mass = 1450 [kg];
        part :>> engine { attribute :>> power = 85 [kW]; }
        part :>> tank { attribute :>> capacity = 50 [L]; }
    }
}
