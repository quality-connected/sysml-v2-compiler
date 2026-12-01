// Requirements on a vehicle, a constraint that checks one, and a satisfy.
package RequirementsExample {
    private import ISQ::*;
    private import SI::*;

    part def Vehicle {
        attribute mass : MassValue;
    }

    requirement def MassLimit {
        doc /* The mass of the vehicle shall not exceed the limit. */
        subject vehicle : Vehicle;
        attribute limit : MassValue;
        require constraint { vehicle.mass <= limit }
    }

    part car : Vehicle {
        attribute :>> mass = 1450 [kg];
    }

    requirement carMass : MassLimit {
        subject :>> vehicle = car;
        attribute :>> limit = 1600 [kg];
    }

    satisfy carMass by car;
}
