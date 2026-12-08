/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// EDIT THIS FILE!  THIS IS SCAFFOLDING FOR YOU TO OWN!
// NOTE: json tags are required.  Any new fields you add must have json tags for the fields to be serialized.

type LogStackPhase string

const (
	LogStackPhasePending  LogStackPhase = "Pending"
	LogStackPhaseRunning  LogStackPhase = "Running"
	LogStackPhaseDegraded LogStackPhase = "Degraded"
)

const (
	ConditionTypeAvailable   = "Available"
	ConditionTypeProgressing = "Progressing"
	ConditionTypeDegraded    = "Degraded"
)

const (
	ReasonMinimumReplicasAvailable   = "MinimumReplicasAvailable"
	ReasonMinimumReplicasUnavailable = "MinimumReplicasUnavailable"
	ReasonReplicasSetUpdated         = "ReplicasSetUpdated"
	ReasonNewReplicaSetAvailable     = "NewReplicaSetAvailable"
	ReasonPartialReplicasReady       = "PartialReplicasReady"
	ReasonHealthy                    = "Healthy"
)

// LogStackSpec defines the desired state of LogStack
type LogStackSpec struct {

	// Replicas is the number of log-ingester pods to run
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=10
	// +kubebuilder:default=1
	Replicas int32 `json:"replicas,omitempty"`

	// Image is the container image used for the log-ingester pods
	// +kubebuilder:default="nginx:alpine"
	Image string `json:"image,omitempty"`

	// RetentionHours defines how long logs are kept before compaction.
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:default=24
	RetentionHours int32 `json:"retentionHours,omitempty"`
}

// LogStackStatus defines the observed state of LogStack.
type LogStackStatus struct {
	// INSERT ADDITIONAL STATUS FIELD - define observed state of cluster
	// Important: Run "make" to regenerate code after modifying this file

	// For Kubernetes API conventions, see:
	// https://github.com/kubernetes/community/blob/master/contributors/devel/sig-architecture/api-conventions.md#typical-status-properties

	// conditions represent the current state of the LogStack resource.
	// Each condition has a unique type and reflects the status of a specific aspect of the resource.
	//
	// Standard condition types include:
	// - "Available": the resource is fully functional
	// - "Progressing": the resource is being created or updated
	// - "Degraded": the resource failed to reach or maintain its desired state
	//
	// The status of each condition is one of True, False, or Unknown.
	// +listType=map
	// +listMapKey=type
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`

	// --

	// ReadyReplicas tracks how many ingester pods are currently passing readiness probe.
	ReadyReplicas int32 `json:"readyReplicas,omitempty"`

	// Phase summarizes the lifecircle states (Pending, Running, Degraded)
	Phase LogStackPhase `json:"phase,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status

// LogStack is the Schema for the logstacks API
type LogStack struct {
	metav1.TypeMeta `json:",inline"`

	// metadata is a standard object metadata
	// +optional
	metav1.ObjectMeta `json:"metadata,omitzero"`

	// spec defines the desired state of LogStack
	// +required
	Spec LogStackSpec `json:"spec"`

	// status defines the observed state of LogStack
	// +optional
	Status LogStackStatus `json:"status,omitzero"`
}

// +kubebuilder:object:root=true

// LogStackList contains a list of LogStack
type LogStackList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []LogStack `json:"items"`
}

func init() {
	SchemeBuilder.Register(func(s *runtime.Scheme) error {
		s.AddKnownTypes(SchemeGroupVersion, &LogStack{}, &LogStackList{})
		return nil
	})
}
